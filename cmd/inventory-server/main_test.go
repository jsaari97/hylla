package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestInventoryExchange(t *testing.T) {
	reports := make(chan wifi.Inventory, 5)
	server := httptest.NewTLSServer(receiver("test", nil, func(inv wifi.Inventory) { reports <- inv }))
	defer server.Close()
	pair := wifi.Pairing{Key: "test", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
	root := t.TempDir()
	dir := filepath.Join(root, "Hylla")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := pair.Report(t.Context(), root); err == nil {
		t.Fatal("accepted missing marker")
	}
	if err := os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600); err != nil {
		t.Fatal(err)
	}
	wrong := pair
	wrong.Key = "wrong"
	if err := wrong.Report(t.Context(), root); err == nil {
		t.Fatal("accepted wrong key")
	}
	wrong = pair
	wrong.Certificate = nil
	if err := wrong.Report(t.Context(), root); err == nil {
		t.Fatal("accepted missing certificate")
	}
	if len(reports) != 0 {
		t.Fatal("failed report changed inventory")
	}
	const id = "792ac999-2e6a-4daa-a49b-1e07b2af3759"
	for _, want := range [][]string{{}, {id}} {
		if len(want) > 0 {
			if err := os.WriteFile(filepath.Join(dir, id+".kepub.epub"), []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := pair.Report(t.Context(), root); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-reports:
			if got.IDs == nil || !slices.Equal(got.IDs, want) {
				t.Fatal(got)
			}
		default:
			t.Fatal("missing report")
		}
	}
}

func TestInvalidReports(t *testing.T) {
	h := receiver("key", nil, func(wifi.Inventory) { t.Fatal("accepted invalid report") })
	for _, body := range []string{`{}`, `{"ids":null}`, `{"ids":["bad"]}`, `{"ids":[]}` + " {}", `{"ids":[`} {
		r := httptest.NewRequest(http.MethodPost, "/v1/inventory", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer key")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatal(body, w.Code)
		}
	}
}
