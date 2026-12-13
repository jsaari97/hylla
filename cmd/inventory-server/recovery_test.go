package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
	"github.com/jsaari97/hylla/internal/testbook"
)

func TestSyncRecovery(t *testing.T) {
	for _, mode := range []string{"lost acknowledgment", "lost receipt", "truncated download", "lost removal report", "lost removal command", "manual deletion", "changed copy"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			libraryPath := filepath.Join(root, "library")
			lib, err := library.Create(ctx, libraryPath)
			must(err)
			defer func() { lib.Close() }()
			data := testbook.PDF()
			src := filepath.Join(root, "book.pdf")
			must(os.WriteFile(src, data, 0600))
			imported, err := lib.Import(ctx, src)
			must(err)
			book := imported.Book.ID
			pair := uuid.New().String()
			dir := filepath.Join(root, "Hylla")
			must(os.Mkdir(dir, 0700))
			must(os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600))
			path := filepath.Join(dir, book+".pdf")
			handler := func() http.Handler { return pairedHandler(func(h string) bool { return h == "Bearer key" }, pair, lib) }
			run := func(h http.Handler) error {
				server := httptest.NewTLSServer(h)
				defer server.Close()
				reader := wifi.Pairing{Key: "key", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
				_, err := reader.Sync(ctx, root)
				return err
			}
			scan := func() storage.KoboInventory {
				v, err := storage.LastKoboInventory(ctx, lib.DB, pair)
				must(err)
				return v
			}
			requests := func() []storage.KoboRequest { q, err := storage.KoboRequests(ctx, lib.DB, pair); must(err); return q }
			must(run(handler()))
			id, err := storage.QueueKoboRequest(ctx, lib.DB, pair, book, "send")
			must(err)
			if strings.Contains(mode, "removal") {
				must(run(handler()))
				id, err = storage.QueueKoboRequest(ctx, lib.DB, pair, book, "remove")
				must(err)
			}
			previous := scan().SuccessfulAt
			if previous.IsZero() {
				t.Fatal("no successful sync")
			}
			h := handler()
			var reports atomic.Int32
			fault := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v2/result" {
					attempt := reports.Add(1)
					if mode == "lost acknowledgment" {
						if attempt == 1 {
							rec := httptest.NewRecorder()
							h.ServeHTTP(rec, r)
							if rec.Code != 204 {
								t.Errorf("first result: %d", rec.Code)
							}
							panic(http.ErrAbortHandler)
						}
						h.ServeHTTP(w, r)
						return
					}
					w.WriteHeader(503)
					return
				}
				if mode == "truncated download" || mode == "lost removal command" {
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, r)
					if mode == "lost removal command" {
						panic(http.ErrAbortHandler)
					}
					for name, values := range rec.Header() {
						w.Header()[name] = values
					}
					w.Write(rec.Body.Bytes()[:10])
					return
				}
				h.ServeHTTP(w, r)
			})
			err = run(fault)
			if mode == "lost acknowledgment" {
				must(err)
				if reports.Load() != 2 || len(requests()) != 0 {
					t.Fatal("result not acknowledged")
				}
				var count int
				must(lib.DB.QueryRow("SELECT count(*) FROM kobo_transfers").Scan(&count))
				if count != 1 {
					t.Fatal("missing ownership")
				}
				return
			}
			if err == nil {
				t.Fatal("expected interruption")
			}
			if !scan().SuccessfulAt.Equal(previous) {
				t.Fatal("failed session changed success time")
			}
			if q := requests(); len(q) != 1 || q[0].State != "accepted" {
				t.Fatal(q)
			}
			if _, err := storage.RetryKoboSend(ctx, lib.DB, pair, id); err == nil {
				t.Fatal("premature retry")
			}
			must(lib.Close())
			lib, err = library.Open(ctx, libraryPath)
			must(err)
			if mode == "manual deletion" {
				must(os.Remove(path))
			}
			if mode == "changed copy" {
				data[0] = '!'
				must(os.WriteFile(path, data, 0600))
			}
			err = run(handler())
			want := "failed"
			switch mode {
			case "lost receipt":
				want = "present"
				must(err)
			case "lost removal report":
				want = "absent"
				must(err)
			default:
				if err == nil || !scan().SuccessfulAt.Equal(previous) {
					t.Fatal("unconfirmed change reported as successful")
				}
			}
			if len(requests()) != 0 {
				t.Fatal("request stuck")
			}
			var status string
			must(lib.DB.QueryRow("SELECT status FROM kobo_results WHERE request_id=?", id).Scan(&status))
			if status != want {
				t.Fatal(status, want)
			}
			got, err := os.ReadFile(path)
			switch mode {
			case "truncated download", "manual deletion", "lost removal report":
				if !os.IsNotExist(err) {
					t.Fatal("unexpected file", err)
				}
			default:
				must(err)
				if !bytes.Equal(got, data) {
					t.Fatal("file changed during recovery")
				}
			}
			retry, err := storage.RetryKoboSend(ctx, lib.DB, pair, id)
			if mode == "truncated download" || mode == "manual deletion" {
				must(err)
				if retry == id {
					t.Fatal("reused old ID")
				}
				must(run(handler()))
				got, err = os.ReadFile(path)
				must(err)
				if !bytes.Equal(got, data) {
					t.Fatal("retry failed")
				}
			} else if err == nil {
				t.Fatal("invalid retry")
			}
			if mode == "lost receipt" {
				var count int
				must(lib.DB.QueryRow("SELECT count(*) FROM kobo_transfers").Scan(&count))
				if count != 0 {
					t.Fatal("granted ownership without receipt")
				}
			}
		})
	}
}
