package syncserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
)

// Handler borrows the library. The caller must stop serving before closing it.
func Handler(authorize func(string) bool, id string, lib *library.Library) http.Handler {
	s := &queueServer{lib: lib, pair: id}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sync", s.sync)
	mux.HandleFunc("POST /v2/result", s.result)
	mux.HandleFunc("POST /v1/inventory", func(w http.ResponseWriter, r *http.Request) {
		var inv wifi.Inventory
		if !decodeReport(w, r, &inv) || inv.Result != "" || inv.Receipt != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := lib.CheckAvailable(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if err := storage.SaveKoboInventory(r.Context(), lib.DB, id, inv.IDs); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorize(r.Header.Get("Authorization")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Queue checks the same preconditions for desktop and command-line requests.
// The reader checks the actual file again before removal.
func Queue(ctx context.Context, lib *library.Library, pair, book, action string) (int64, error) {
	switch action {
	case "send":
		if _, err := lib.BookPath(ctx, book); err != nil {
			return 0, err
		}
	case "remove":
		var owned bool
		if err := lib.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM kobo_transfers WHERE pairing_id=? AND book_id=?)", pair, book).Scan(&owned); err != nil {
			return 0, err
		}
		if !owned {
			return 0, errors.New("no verified Wi-Fi transfer")
		}
	default:
		return 0, errors.New("invalid Kobo action")
	}
	if err := lib.CheckAvailable(); err != nil {
		return 0, err
	}
	return storage.QueueKoboRequest(ctx, lib.DB, pair, book, action)
}
