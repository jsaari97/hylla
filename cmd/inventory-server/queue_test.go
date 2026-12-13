package main

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/jsaari97/hylla/internal/kobo/managed"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
)

func TestPairedQueue(t *testing.T) {
	for _, mode := range []string{"normal", "absent", "pdf", "usb", "changed", "legacy", "manual", "cancel", "wrong key", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			lib, err := library.Create(ctx, filepath.Join(root, "library"))
			must(err)
			defer lib.Close()
			data, err := sampleBook()
			must(err)
			ext, suffix := ".epub", managed.KEPUBSuffix
			if mode == "pdf" || mode == "usb" {
				ext, suffix = ".pdf", ".pdf"
				data = queuePDF()
			}
			source := filepath.Join(root, "input"+ext)
			must(os.WriteFile(source, data, 0600))
			imported, err := lib.Import(ctx, source)
			must(err)
			book := imported.Book.ID
			pair := uuid.New().String()
			server := httptest.NewTLSServer(pairedHandler(func(header string) bool { return header == "Bearer test" }, pair, lib))
			defer server.Close()
			reader := wifi.Pairing{Key: "test", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
			dir := filepath.Join(root, "Hylla")
			must(os.Mkdir(dir, 0700))
			must(os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600))
			path := filepath.Join(dir, book+suffix)
			input := func(line string) { queueInput(lib, pair, strings.NewReader(line)) }
			if mode == "usb" {
				must(os.WriteFile(path, data, 0600))
			}
			input("send " + book)
			if mode == "legacy" {
				must(os.WriteFile(filepath.Join(dir, book+".epub"), data, 0600))
			}
			if mode == "cancel" {
				input("cancel 1")
			}
			if mode == "wrong key" {
				reader.Key = "wrong"
			}
			_, err = reader.Sync(ctx, root)
			if mode == "wrong key" || mode == "legacy" {
				if err == nil {
					t.Fatal("expected rejection")
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("unexpected file")
				}
				if mode == "legacy" {
					original, err := os.ReadFile(filepath.Join(dir, book+".epub"))
					must(err)
					if !bytes.Equal(original, data) {
						t.Fatal("changed legacy file")
					}
					input("remove " + book)
					q, err := storage.KoboRequests(ctx, lib.DB, pair)
					must(err)
					if len(q) != 0 {
						t.Fatal(q)
					}
				}
				return
			}
			must(err)
			if mode == "cancel" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("cancelled send ran")
				}
				return
			}
			saved, err := os.ReadFile(path)
			must(err)
			if len(saved) == 0 {
				t.Fatal("empty book")
			}
			original, err := os.ReadFile(filepath.Join(lib.Root, "books", book+ext))
			must(err)
			if !bytes.Equal(original, data) {
				t.Fatal("library changed")
			}
			if ext == ".pdf" && !bytes.Equal(saved, data) {
				t.Fatal("PDF changed")
			}
			if mode == "usb" {
				input("remove " + book)
				q, err := storage.KoboRequests(ctx, lib.DB, pair)
				must(err)
				if len(q) != 0 {
					t.Fatal("USB file adopted")
				}
				return
			}
			if mode == "manual" {
				must(os.Remove(path))
				_, err = reader.Sync(ctx, root)
				must(err)
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("resent after manual deletion")
				}
				return
			}
			input("remove " + book)
			switch mode {
			case "absent":
				must(os.Remove(path))
			case "changed":
				saved = []byte("replacement")
				must(os.WriteFile(path, saved, 0600))
			case "replacement":
				must(os.Rename(path, path+".old"))
				must(os.WriteFile(path, saved, 0600))
			}
			_, err = reader.Sync(ctx, root)
			want := "removed"
			if mode == "absent" {
				want = "absent"
				must(err)
			} else if mode == "normal" || mode == "pdf" {
				must(err)
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("book remains")
				}
			} else {
				want = "failed"
				if err == nil {
					t.Fatal("accepted changed file")
				}
				got, err := os.ReadFile(path)
				must(err)
				if !bytes.Equal(got, saved) {
					t.Fatal("changed file lost")
				}
			}
			var status string
			must(lib.DB.QueryRow("SELECT status FROM kobo_results WHERE pairing_id=? AND action='remove'", pair).Scan(&status))
			if status != want {
				t.Fatal(status)
			}
			q, err := storage.KoboRequests(ctx, lib.DB, pair)
			must(err)
			if len(q) != 0 {
				t.Fatal(q)
			}
		})
	}
}

func queuePDF() []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, obj := range []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] >>"} {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	pos := b.Len()
	b.WriteString("xref\n0 4\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", pos)
	return b.Bytes()
}
