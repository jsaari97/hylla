//go:build linux || darwin

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestMenuTransfer(t *testing.T) {
	delay := time.Millisecond
	if os.Getenv("HYLLA_SLOW_TEST") == "1" {
		delay = 8 * time.Second
	}
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	dir := filepath.Join(root, "Hylla")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(dir, 0700))
	must(os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600))
	payload := bytes.Repeat([]byte("book"), 32768)
	cmd := wifi.Command{Request: 1, Action: "send", Suffix: ".pdf", Removal: wifi.Removal{ID: wifi.SampleID, Size: int64(len(payload)), Digest: fmt.Sprintf("%x", sha256.Sum256(payload))}}
	header, err := json.Marshal(cmd)
	must(err)
	started := make(chan struct{})
	resume := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sync", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Hylla-Command", string(header))
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		select {
		case <-resume:
		case <-r.Context().Done():
			return
		}
		step := len(payload) / 4
		for off := 0; off < len(payload); off += step {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
			w.Write(payload[off : off+step])
			w.(http.Flusher).Flush()
		}
	})
	mux.HandleFunc("POST /v2/result", func(w http.ResponseWriter, r *http.Request) {
		var result wifi.Result
		if json.NewDecoder(r.Body).Decode(&result) != nil || result.Status != "verified" || result.Receipt == "" {
			t.Error("missing receipt")
		}
		w.WriteHeader(204)
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	pair := wifi.Pairing{Key: "private", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
	data, err := json.Marshal(pair)
	must(err)
	path := filepath.Join(root, "pairing.json")
	must(os.WriteFile(path, data, 0600))
	if got := menuSync(path, root, true); got != noStatus {
		t.Fatal(got)
	}
	done := make(chan string, 1)
	go func() { done <- menuSync(path, root, false) }()
	select {
	case <-started:
	case msg := <-done:
		t.Fatal(msg)
	case <-time.After(5 * time.Second):
		t.Fatal("sync did not start")
	}
	status := menuSync(path, root, true)
	duplicate := menuSync(path, root, false)
	close(resume)
	if status != busy || duplicate != busy {
		t.Fatal(status, duplicate)
	}
	result := <-done
	if result != "Book received. Refresh books." || menuSync(path, root, true) != result {
		t.Fatal(result)
	}
	saved, err := os.ReadFile(filepath.Join(dir, wifi.SampleID+".pdf"))
	must(err)
	files, err := filepath.Glob(filepath.Join(root, "hylla-*.status"))
	must(err)
	if len(files) != 1 {
		t.Fatal(files)
	}
	must(os.WriteFile(files[0], bytes.Repeat([]byte("X"), 64), 0600))
	if got := menuSync(path, root, true); got != interrupted {
		t.Fatal(got)
	}
	must(os.WriteFile(files[0], nil, 0600))
	if got := menuSync(path, root, true); got != interrupted {
		t.Fatal(got)
	}
	if !bytes.Equal(saved, payload) {
		t.Fatal("incorrect book")
	}
}
