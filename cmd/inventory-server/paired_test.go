package main

import (
	"bytes"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
)

func TestPersistentPairing(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	store := pairing.Store{Directory: t.TempDir()}
	addr := listener.Addr().(*net.TCPAddr).AddrPort()
	if _, _, err := store.Create(netip.MustParseAddrPort("0.0.0.0:8787")); err == nil {
		t.Fatal("accepted wildcard")
	}
	id, p, err := store.Create(addr)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(store.Directory, id+".json"))
	if err != nil || bytes.Contains(saved, []byte(p.Key)) {
		t.Fatal("unsafe desktop record", err)
	}
	server, err := store.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.Create(t.Context(), filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	h := pairedHandler(server.Authorize, id, lib.DB)
	https := http.Server{Handler: h, TLSConfig: &tls.Config{Certificates: []tls.Certificate{server.Certificate}}}
	defer https.Close()
	go https.ServeTLS(listener, "", "")
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Hylla"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Hylla", ".hylla"), []byte("Hylla USB v1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.Report(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	inv, err := storage.LastKoboInventory(t.Context(), lib.DB, id)
	if err != nil || inv.IDs == nil || len(inv.IDs) != 0 {
		t.Fatal(inv, err)
	}
	otherID, other, err := store.Create(addr)
	if err != nil {
		t.Fatal(err)
	}
	wrong := p
	wrong.Key = other.Key
	if err := wrong.Report(t.Context(), root); err == nil {
		t.Fatal("accepted other reader")
	}
	if err := other.Report(t.Context(), root); err == nil {
		t.Fatal("accepted wrong server certificate")
	}
	if err := store.Revoke("../other"); err == nil {
		t.Fatal("accepted invalid ID")
	}
	if err := lib.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.Report(t.Context(), root); err == nil {
		t.Fatal("acknowledged failed save")
	}
	if err := store.Revoke(id); err != nil {
		t.Fatal(err)
	}
	if err := p.Report(t.Context(), root); err == nil {
		t.Fatal("accepted revoked reader")
	}
	if _, err := store.Load(id); err == nil {
		t.Fatal("reloaded revoked pairing")
	}
	if _, err := store.Load(otherID); err != nil {
		t.Fatal(err)
	}
}
