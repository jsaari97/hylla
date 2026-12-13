package kobo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
)

func TestUninstall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the reader for ARM")
	}
	// Use the real program format so tests exercise the production ownership check.
	path := filepath.Join(t.TempDir(), "reader")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w", "-o", path, "../../cmd/hylla-reader")
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm", "GOARM=7", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build reader: %v %s", err, out)
	}
	program, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"normal", "legacy", "foreground", "extra", "revoked", "menu changed", "reader changed", "pairing changed", "pairing link", "pending", "backup failure", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			d := setupFixture(t)
			menu := makeMenu(t, d)
			app := filepath.Join(d.root.Name(), ".adds", "hylla")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(os.Mkdir(app, 0700))
			store := pairing.Store{Directory: t.TempDir()}
			addr := netip.MustParseAddrPort("127.0.0.1:8787")
			key, p, err := store.Create(addr)
			must(err)
			server, err := store.Load(key)
			must(err)
			other, peer, err := store.Create(addr)
			must(err)
			config, err := json.Marshal(p)
			must(err)
			write(t, filepath.Join(menu, "hylla"), menuText)
			must(os.WriteFile(filepath.Join(app, "reader"), program, 0700))
			write(t, filepath.Join(app, "pairing.json"), string(config))
			write(t, filepath.Join(app, "._reader"), "\x00\x05\x16\x07\x00\x02\x00\x00Mac OS X        metadata")
			books, err := d.booksDir(true)
			must(err)
			books.Close()
			keep := map[string]string{
				"Hylla/" + id + ".epub":   "USB book",
				"Hylla/.hylla":            "Hylla USB v1",
				".kobo/KoboReader.sqlite": "unchanged",
				".adds/nm/custom":         "other",
				".adds/nm/doc":            "NickelMenu",
				".adds/nm/hylla-sync-21":  "test entry",
			}
			for name, value := range keep {
				write(t, filepath.Join(d.root.Name(), name), value)
			}
			backup := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			expectFailure := true
			switch mode {
			case "normal":
				expectFailure = false
			case "foreground":
				write(t, filepath.Join(menu, "hylla"), foregroundMenu)
				expectFailure = false
			case "legacy":
				write(t, filepath.Join(menu, "hylla"), legacyMenu)
				expectFailure = false
			case "extra":
				write(t, filepath.Join(app, "._pairing.json"), "unrelated")
				expectFailure = false
			case "revoked":
				must(store.Revoke(key))
				expectFailure = false
			case "menu changed":
				write(t, filepath.Join(menu, "hylla"), menuText+"custom")
			case "reader changed":
				write(t, filepath.Join(app, "reader"), "another app")
			case "pairing changed":
				p.Key = peer.Key
				bad, err := json.Marshal(p)
				must(err)
				write(t, filepath.Join(app, "pairing.json"), string(bad))
			case "pairing link":
				must(os.Remove(filepath.Join(app, "pairing.json")))
				must(os.Symlink("../nm/custom", filepath.Join(app, "pairing.json")))
			case "pending":
				write(t, filepath.Join(d.root.Name(), ".kobo", "KoboRoot.tgz"), "pending")
			case "backup failure":
				backup = filepath.Join(backup, "occupied")
				write(t, backup, "existing")
			case "canceled":
				cancel()
			}
			auth := "Bearer " + p.Key
			if !expectFailure {
				preview, err := d.uninstall(ctx, store, backup, true)
				must(err)
				if len(preview.Files) != 4 || preview.Backup != "" {
					t.Fatal(preview)
				}
				entries, err := os.ReadDir(backup)
				must(err)
				if len(entries) != 0 || server.Authorize(auth) != (mode != "revoked") {
					t.Fatal("preview changed state")
				}
			}
			result, err := d.uninstall(ctx, store, backup, false)
			if (err != nil) != expectFailure {
				t.Fatal(mode, err)
			}
			for name, value := range keep {
				b, err := d.root.ReadFile(name)
				if err != nil || string(b) != value {
					t.Fatal("changed", name, err)
				}
			}
			_, err = store.Load(other)
			must(err)
			if expectFailure {
				_, err = store.Load(key)
				must(err)
				for _, name := range []string{".adds/nm/hylla", ".adds/hylla/reader", ".adds/hylla/pairing.json"} {
					_, err = d.root.Lstat(name)
					must(err)
				}
				return
			}
			if server.Authorize(auth) {
				t.Fatal("pairing still active")
			}
			if _, err := store.Load(key); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("desktop credentials remain", err)
			}
			for _, file := range result.Files {
				if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("file remains", file, err)
				}
			}
			if _, err := os.Stat(filepath.Join(result.Backup, "hylla")); err != nil {
				t.Fatal(err)
			}
			if mode == "extra" {
				b, err := os.ReadFile(filepath.Join(app, "._pairing.json"))
				if err != nil || string(b) != "unrelated" || !result.FolderKept {
					t.Fatal("unrelated file lost")
				}
			} else {
				if _, err := os.Stat(app); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("empty directory remains", err)
				}
				again, err := d.uninstall(ctx, store, backup, false)
				if err != nil || len(again.Files) != 0 {
					t.Fatal(again, err)
				}
			}
		})
	}
}

func TestRemovalRollback(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("exclusive USB publication requires macOS")
	}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data := []byte("original")
	if err := dir.WriteFile("menu", data, 0600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("cannot revoke")
	err = commitChanges(t.Context(), []replacement{{dir, "menu", data, nil, 0600}}, func() error { return failure })
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	got, err := dir.ReadFile("menu")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("menu was not restored", err)
	}
}
