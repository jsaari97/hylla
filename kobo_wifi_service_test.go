package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/testbook"
)

func TestDesktopKoboSession(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	store, err := pairing.Local()
	must(err)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	defer listener.Close()
	id, reader, err := store.Create(listener.Addr().(*net.TCPAddr).AddrPort())
	must(err)
	service := &LibraryService{configPath: filepath.Join(root, "settings.json")}
	defer service.ServiceShutdown()
	enable := func() error { return service.EnableKoboWiFi(ctx, id) }
	if enable() == nil {
		t.Fatal("enabled without library")
	}
	open := func(name string) {
		lib, err := library.Create(ctx, filepath.Join(root, name))
		must(err)
		service.useLibrary(lib)
		status, err := service.GetKoboWiFi(ctx)
		must(err)
		if status.Enabled {
			t.Fatal("enabled without consent")
		}
	}
	open("first")
	if enable() == nil {
		t.Fatal("occupied port")
	}
	must(listener.Close())
	must(enable())
	if enable() == nil {
		t.Fatal("duplicate listener")
	}
	src := filepath.Join(root, "source.pdf")
	data := testbook.PDF()
	must(os.WriteFile(src, data, 0600))
	imported, err := service.current.Import(ctx, src)
	must(err)
	book := imported.Book.ID
	queue := func(action string) int64 {
		n, err := service.QueueKoboWiFi(ctx, id, book, action)
		must(err)
		return n
	}
	if _, err := service.QueueKoboWiFi(ctx, "wrong", book, "send"); err == nil {
		t.Fatal("wrong pairing")
	}
	if _, err := service.QueueKoboWiFi(ctx, id, book, "remove"); err == nil {
		t.Fatal("unowned removal")
	}
	must(service.CancelKoboWiFi(ctx, id, queue("send")))
	dir := filepath.Join(root, "Hylla")
	must(os.Mkdir(dir, 0700))
	must(os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600))
	syncReader := func() error { _, err := reader.Sync(ctx, root); return err }
	service.wifi.gate.Lock()
	blocked := syncReader()
	service.wifi.gate.Unlock()
	if !errors.Is(blocked, wifi.ErrInventory) {
		t.Fatal("Wi-Fi request during USB transfer", blocked)
	}
	// The Mac goes offline before the reader accepts the request.
	// Use the same pairing and library after the server restarts.
	checkOffline := func(request int64) {
		t.Helper()
		before, err := service.GetKoboWiFi(ctx)
		must(err)
		if !before.Enabled || before.PairingID != id || before.Inventory.SuccessfulAt.IsZero() {
			t.Fatal("missing initial inventory", before)
		}
		if len(before.Requests) != 1 || before.Requests[0].ID != request || before.Requests[0].State != "pending" {
			t.Fatal(before)
		}
		must(service.DisableKoboWiFi())
		if err := syncReader(); !errors.Is(err, syscall.ECONNREFUSED) {
			t.Fatal("expected a refused connection", err)
		}
		if _, err := service.QueueKoboWiFi(ctx, id, book, "send"); err == nil {
			t.Fatal("queued while disabled")
		}

		// A listening computer can also fail to respond during the TLS handshake.
		silent, err := net.Listen("tcp4", reader.Address.String())
		must(err)
		timeout, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		_, err = reader.Sync(timeout, root)
		cancel()
		must(silent.Close())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("expected a connection timeout", err)
		}

		must(enable())
		after, err := service.GetKoboWiFi(ctx)
		must(err)
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("offline sync changed library state: before=%+v after=%+v", before, after)
		}
	}
	must(syncReader())
	checkOffline(queue("send"))
	path := filepath.Join(dir, book+".pdf")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("book created while offline", err)
	}
	must(syncReader())
	saved, err := os.ReadFile(path)
	must(err)
	if !bytes.Equal(saved, data) {
		t.Fatal("incorrect PDF")
	}
	status, err := service.GetKoboWiFi(ctx)
	must(err)
	if len(status.Results) != 1 || status.Results[0].Status != "verified" || len(status.Inventory.IDs) != 1 || status.Inventory.IDs[0] != book {
		t.Fatal(status)
	}
	checkOffline(queue("remove"))
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("book changed while offline", err)
	}
	must(syncReader())
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("book remains")
	}
	queue("send")
	// Block a request in the decoder. Shutdown must wait until the
	// handler exits before closing the library.
	body, writer := io.Pipe()
	defer writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/v2/sync", body)
	req.Header.Set("Authorization", "Bearer "+reader.Key)
	entered := make(chan struct{})
	req.Body = &signaledBody{ReadCloser: body, entered: entered}
	handler := service.wifi.server.Handler
	finished := make(chan struct{})
	go func() { defer close(finished); handler.ServeHTTP(httptest.NewRecorder(), req) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	if err := service.SendToKobo(ctx, "", book); err == nil || !strings.Contains(err.Error(), "Wi-Fi sync") {
		t.Fatal("USB write not blocked", err)
	}
	done := service.wifi.done
	shutdown := make(chan error, 1)
	go func() { shutdown <- service.ServiceShutdown() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not stop")
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown left an active handler")
	default:
	}
	must(writer.Close())
	<-finished
	must(<-shutdown)
	if syncReader() == nil {
		t.Fatal("shutdown left listener active")
	}
	open("second")
	must(enable())
	must(syncReader())
	status, err = service.GetKoboWiFi(ctx)
	must(err)
	if len(status.Requests) != 0 || len(status.Results) != 0 || len(status.Inventory.IDs) != 0 {
		t.Fatal("crossed libraries", status)
	}
	must(store.Revoke(id))
	if !errors.Is(syncReader(), wifi.ErrAccess) {
		t.Fatal("revocation ignored")
	}
	must(service.DisableKoboWiFi())
	if enable() == nil {
		t.Fatal("reopened revoked pairing")
	}
}

type signaledBody struct {
	io.ReadCloser
	entered chan struct{}
}

func (b *signaledBody) Read(buf []byte) (int, error) {
	if b.entered != nil {
		close(b.entered)
		b.entered = nil
	}
	return b.ReadCloser.Read(buf)
}

func TestEjectKoboDuringWiFiSync(t *testing.T) {
	session := &koboSession{}
	service := &LibraryService{wifi: session}
	session.gate.RLock()
	defer session.gate.RUnlock()

	if err := service.EjectKobo(t.Context(), ""); !errors.Is(err, errKoboEjectDuringSync) {
		t.Fatalf("eject during Wi-Fi sync returned %v", err)
	}
}

func TestGetKoboWiFiWithoutLibrary(t *testing.T) {
	service := &LibraryService{wifi: &koboSession{}}
	status, err := service.GetKoboWiFi(t.Context())
	if err == nil || status.Enabled {
		t.Fatalf("Wi-Fi status without a library returned %+v, %v", status, err)
	}
}
