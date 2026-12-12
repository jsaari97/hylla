package main

import (
	"bytes"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestRemoteRemoval(t *testing.T) {
	for _, mode := range []string{"normal", "usb", "changed", "replacement", "legacy", "link", "marker", "absent", "wrong key", "manual"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "Hylla")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			must := func(err error) {
				if err != nil {
					t.Fatal(err)
				}
			}
			write := func(path string, data []byte) { must(os.WriteFile(path, data, 0600)) }
			check := func(path string, want []byte) {
				got, err := os.ReadFile(path)
				must(err)
				if !bytes.Equal(got, want) {
					t.Fatal("unexpected file contents", path)
				}
			}
			marker := filepath.Join(dir, ".hylla")
			write(marker, []byte("Hylla USB v1"))
			original := filepath.Join(dir, "00000000-0000-4000-8000-000000000001.kepub.epub")
			write(original, []byte("original"))
			defer check(original, []byte("original"))
			path := filepath.Join(dir, wifi.SampleID+".kepub.epub")
			data := []byte("sample")
			if mode == "usb" {
				write(path, data)
			}
			s := newSession(data)
			server := httptest.NewTLSServer(s.handler("key", data, func(wifi.Inventory) {}))
			defer server.Close()
			pair := wifi.Pairing{Key: "key", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
			run := func(want string) {
				result, err := pair.SyncSample(t.Context(), root)
				must(err)
				if result != want {
					t.Fatal(result, want)
				}
			}
			if s.queueRemoval() {
				t.Fatal("accepted before send")
			}
			if mode == "usb" {
				run(wifi.Present)
				if s.queueRemoval() {
					t.Fatal("adopted USB file")
				}
				check(path, data)
				return
			}
			run(wifi.Verified)
			run(wifi.Idle)
			check(path, data)
			if mode == "manual" {
				must(os.Remove(path))
				run(wifi.Idle)
				if s.queueRemoval() {
					t.Fatal("stale ownership")
				}
				return
			}
			if !s.queueRemoval() || s.queueRemoval() {
				t.Fatal("wrong queue state")
			}
			switch mode {
			case "normal", "absent":
				if mode == "absent" {
					must(os.Remove(path))
					run(wifi.Absent)
				} else {
					run(wifi.Removed)
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("sample remains")
				}
				if s.queueRemoval() {
					t.Fatal("repeated removal")
				}
				write(path, data)
				run(wifi.Idle)
				check(path, data)
				return
			case "changed":
				data = []byte("edited")
				write(path, data)
			case "replacement":
				must(os.Rename(path, path+".old"))
				write(path, data)
			case "legacy":
				write(filepath.Join(dir, wifi.SampleID+".epub"), data)
			case "link":
				must(os.Rename(path, path+".old"))
				must(os.Symlink(path+".old", path))
			case "marker":
				write(marker, []byte("wrong"))
			case "wrong key":
				pair.Key = "wrong"
			}
			if _, err := pair.SyncSample(t.Context(), root); err == nil {
				t.Fatal("accepted unsafe removal")
			}
			check(path, data)
		})
	}
}
