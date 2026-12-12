package kobo

import (
	"bytes"
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestRestorePairing(t *testing.T) {
	store := pairing.Store{Directory: t.TempDir()}
	addr := netip.MustParseAddrPort("127.0.0.1:8787")
	id, old, err := store.Create(addr)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data, _ := json.Marshal(old)
	if err := dir.WriteFile("pairing.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := restorePairing(dir, store, addr); err == nil {
		t.Fatal("overwrote live pairing")
	}
	if err := store.Revoke(id); err != nil {
		t.Fatal(err)
	}
	change, newID, err := restorePairing(dir, store, addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyChanges(t.Context(), []replacement{change}); err != nil {
		t.Fatal(err)
	}
	saved, err := dir.ReadFile("pairing.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wifi.Pairing
	if json.Unmarshal(saved, &p) != nil || old.Key == p.Key || id == newID || bytes.Equal(old.Certificate, p.Certificate) {
		t.Fatal("expected new credentials")
	}
	server, err := store.Load(newID)
	if err != nil {
		t.Fatal(err)
	}
	if !server.Authorize("Bearer "+p.Key) || server.Authorize("Bearer "+old.Key) {
		t.Fatal("incorrect access")
	}
	if err := dir.WriteFile("pairing.json", []byte("not Hylla"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := restorePairing(dir, store, addr); err == nil {
		t.Fatal("accepted unrelated configuration")
	}
}

func TestUpdateRollback(t *testing.T) {
	for _, mode := range []string{"success", "cancel", "conflict", "link"} {
		t.Run(mode, func(t *testing.T) {
			path := t.TempDir()
			dir, err := os.OpenRoot(path)
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			write(t, filepath.Join(path, "reader"), "original")
			write(t, filepath.Join(path, "pairing.json"), "keep")
			changes := []replacement{
				{dir, "reader", []byte("original"), []byte("updated"), 0700},
				{dir, "menu", []byte("original"), []byte("updated"), 0600},
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "link":
				if err := dir.Symlink("reader", "menu"); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				write(t, filepath.Join(path, "menu"), "modified")
			default:
				write(t, filepath.Join(path, "menu"), "original")
			}
			if mode == "cancel" {
				cancel()
			}
			err = applyChanges(ctx, changes)
			if (err == nil) != (mode == "success") {
				t.Fatal("unexpected result", err)
			}
			want := "original"
			if mode == "success" {
				want = "updated"
			}
			if b, err := dir.ReadFile("reader"); err != nil || string(b) != want {
				t.Fatal("reader", err)
			}
			if mode == "conflict" {
				want = "modified"
			}
			if b, err := dir.ReadFile("menu"); err != nil || string(b) != want {
				t.Fatal("menu", err)
			}
			if b, err := dir.ReadFile("pairing.json"); err != nil || string(b) != "keep" {
				t.Fatal("pairing", err)
			}
			if files, err := os.ReadDir(path); err != nil || len(files) != 3 {
				t.Fatal("temporary files", err)
			}
		})
	}
}
