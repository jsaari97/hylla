package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestSample(t *testing.T) {
	data, err := sampleBook()
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	page, err := fs.ReadFile(z, "page.xhtml")
	if err != nil || !bytes.Contains(page, []byte("koboSpan")) {
		t.Fatal("missing KEPUB spans", err)
	}
	for _, mode := range []string{"normal", "corrupt", "truncated", "conflict", "legacy", "present", "race", "unauthorized", "lost report"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "Hylla")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			write := func(name string, b []byte) {
				if err := os.WriteFile(name, b, 0600); err != nil {
					t.Error(err)
				}
			}
			write(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"))
			dest := filepath.Join(dir, wifi.SampleID+".kepub.epub")
			other := filepath.Join(dir, wifi.SampleID+".epub")
			keep := []byte("USB copy")
			switch mode {
			case "legacy":
				write(other, keep)
			case "present":
				write(dest, data)
			case "conflict":
				write(dest, keep)
			}
			var downloads atomic.Int32
			var lost atomic.Bool
			reports := make(chan wifi.Inventory, 4)
			h := receiver("key", data, func(i wifi.Inventory) { reports <- i })
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "lost report" && r.Method == "POST" && !lost.Swap(true) {
					w.WriteHeader(503)
					return
				}
				if r.Method == "GET" {
					downloads.Add(1)
					switch mode {
					case "corrupt":
						w.Write(make([]byte, len(data)))
						return
					case "truncated":
						w.Write(data[:len(data)/2])
						return
					case "race":
						write(dest, keep)
					}
				}
				h.ServeHTTP(w, r)
			}))
			defer server.Close()
			p := wifi.Pairing{Key: "key", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
			if mode == "unauthorized" {
				p.Key = "wrong"
			}
			run := func() (string, error) { return p.ReceiveSample(t.Context(), root) }
			result, err := run()
			if mode == "lost report" {
				if err == nil {
					t.Fatal("expected report error")
				}
				result, err = run()
			}
			switch mode {
			case "normal", "present", "lost report":
				want := wifi.Verified
				if mode != "normal" {
					want = wifi.Present
				}
				if err != nil || result != want {
					t.Fatal(result, err)
				}
				if len(reports) != 1 {
					t.Fatal("expected one report")
				}
				inv := <-reports
				if inv.Result != want || !slices.Equal(inv.IDs, []string{wifi.SampleID}) {
					t.Fatal(inv)
				}
				got, err := os.ReadFile(dest)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatal("wrong file", err)
				}
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				if result, err := run(); err != nil || result != wifi.Idle {
					t.Fatal(result, err)
				}
				if _, err := os.Stat(dest); !os.IsNotExist(err) {
					t.Fatal("restored removed book")
				}
			default:
				if err == nil || len(reports) != 0 {
					t.Fatal("accepted failed transfer")
				}
				if mode == "legacy" {
					dest = other
				}
				if mode == "legacy" || mode == "race" || mode == "conflict" {
					got, err := os.ReadFile(dest)
					if err != nil || !bytes.Equal(got, keep) {
						t.Fatal("changed original", err)
					}
				} else if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
					t.Fatal(files, err)
				}
			}
			want := int32(1)
			switch mode {
			case "legacy", "present", "conflict", "unauthorized":
				want = 0
			}
			if downloads.Load() != want {
				t.Fatal("wrong download count", downloads.Load())
			}
		})
	}
}
