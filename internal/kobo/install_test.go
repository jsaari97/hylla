package kobo

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
)

func TestReaderBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader")
	write(t, path, "not a reader")
	if _, err := readerBuild(path, "wrong"); err == nil {
		t.Fatal("ignored digest")
	}
	if _, err := readerBuild(path, fmt.Sprintf("%x", sha256.Sum256([]byte("not a reader")))); err == nil {
		t.Fatal("accepted a non-reader")
	}
}

func TestInstallBlockedBeforePairing(t *testing.T) {
	d := setupFixture(t)
	menu := makeMenu(t, d)
	write(t, filepath.Join(menu, "doc"), "custom")
	write(t, filepath.Join(d.root.Name(), ".kobo", "KoboRoot.tgz"), "pending")
	store := pairing.Store{Directory: t.TempDir()}
	if _, err := d.install(t.Context(), []byte("reader"), netip.MustParseAddrPort("127.0.0.1:8787"), store, t.TempDir()); err == nil {
		t.Fatal("installed on unverified reader")
	}
	if files, err := os.ReadDir(store.Directory); err != nil || len(files) != 0 {
		t.Fatal("unexpected pairing")
	}
	if _, err := d.root.Lstat(".adds/hylla"); !os.IsNotExist(err) {
		t.Fatal("unexpected installation")
	}
}

func TestInstallFiles(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("USB publication requires macOS")
	}
	for _, mode := range []string{"new", "menu conflict", "helper conflict", "cancel", "bad marker"} {
		t.Run(mode, func(t *testing.T) {
			d := setupFixture(t)
			menu := makeMenu(t, d)
			write(t, filepath.Join(menu, "custom"), "keep")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "menu conflict":
				write(t, filepath.Join(menu, "hylla"), "other")
			case "helper conflict":
				write(t, filepath.Join(d.root.Name(), ".adds", "hylla"), "other")
			case "bad marker":
				if err := d.root.Mkdir("Hylla", 0700); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				cancel()
			}
			check := func(name, want string) {
				data, err := d.root.ReadFile(name)
				if err != nil || string(data) != want {
					t.Fatal(name, err)
				}
			}
			err := d.installFiles(ctx, []byte("reader"), []byte("pairing"))
			check(".adds/nm/custom", "keep")
			if mode == "new" {
				if err != nil {
					t.Fatal(err)
				}
				if err := d.installFiles(ctx, []byte("changed"), nil); err == nil {
					t.Fatal("overwrote installation")
				}
				check(".adds/hylla/reader", "reader")
				check(".adds/hylla/pairing.json", "pairing")
				check(".adds/nm/hylla", menuText)
				check("Hylla/.hylla", "Hylla USB v1")
				return
			}
			if err == nil {
				t.Fatal("unexpected success")
			}
			if mode == "helper conflict" {
				check(".adds/hylla", "other")
			} else if _, err := d.root.Stat(".adds/hylla"); !os.IsNotExist(err) {
				t.Fatal("incomplete install")
			}
			if mode == "menu conflict" {
				check(".adds/nm/hylla", "other")
			} else if entries, err := os.ReadDir(menu); err != nil || len(entries) != 1 {
				t.Fatal("menu changed", entries, err)
			}
		})
	}
}
