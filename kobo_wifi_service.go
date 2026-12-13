package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/kobo/syncserver"
	"github.com/jsaari97/hylla/internal/storage"
)

// The listener belongs to one open library. It never acquires the service
// mutex, so shutdown can wait for active handlers before releasing the DB.
type koboSession struct {
	id       string
	server   *http.Server
	done     chan struct{}
	gate     sync.RWMutex
	stopped  bool
	serveErr error
}

type KoboWiFiStatus struct {
	Enabled   bool
	PairingID string
	Requests  []storage.KoboRequest
	Results   []storage.KoboResult
	Inventory storage.KoboInventory
}

func (service *LibraryService) EnableKoboWiFi(ctx context.Context, id string) error {
	store, err := pairing.Local()
	if err != nil {
		return err
	}

	service.mu.Lock()
	defer service.mu.Unlock()
	if service.current == nil {
		return errors.New("open a library first")
	}
	if service.wifi != nil {
		return errors.New("disable the current Kobo Wi-Fi session first")
	}
	peer, err := store.Load(id)
	if err != nil {
		return err
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp4", peer.Address.String())
	if err != nil {
		return err
	}
	s := &koboSession{id: id, done: make(chan struct{})}
	handler := syncserver.Handler(peer.Authorize, id, service.current)
	s.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !s.gate.TryRLock() {
				w.WriteHeader(http.StatusConflict)
				return
			}
			defer s.gate.RUnlock()
			if s.stopped {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			handler.ServeHTTP(w, r)
		}),
		TLSConfig:    &tls.Config{Certificates: []tls.Certificate{peer.Certificate}, MinVersion: tls.VersionTLS12},
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	service.wifi = s
	go func() {
		defer close(s.done)
		if err := s.server.ServeTLS(listener, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.serveErr = err
		}
	}()
	return nil
}

func (service *LibraryService) DisableKoboWiFi() error {
	service.mu.Lock()
	defer service.mu.Unlock()
	return service.stopKoboWiFi()
}

// Caller holds service.mu. Close connections first to unblock body reads.
func (service *LibraryService) stopKoboWiFi() error {
	s := service.wifi
	if s == nil {
		return nil
	}
	err := s.server.Close()
	<-s.done
	s.gate.Lock()
	s.stopped = true
	s.gate.Unlock()
	service.wifi = nil
	return errors.Join(err, s.serveErr)
}

func (service *LibraryService) GetKoboWiFi(ctx context.Context) (KoboWiFiStatus, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	var status KoboWiFiStatus
	if service.wifi == nil {
		return status, nil
	}
	lib := service.current
	if lib == nil {
		return status, errors.New("open a library first")
	}
	s := service.wifi
	status.PairingID = s.id
	select {
	case <-s.done:
		return status, errors.New("Kobo Wi-Fi server stopped")
	default:
		status.Enabled = true
	}
	var err error
	status.Requests, err = storage.KoboRequests(ctx, lib.DB, s.id)
	if err != nil {
		return status, err
	}
	status.Results, err = storage.RecentKoboResults(ctx, lib.DB, s.id)
	if err != nil {
		return status, err
	}
	status.Inventory, err = storage.LastKoboInventory(ctx, lib.DB, s.id)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return status, err
}

func (service *LibraryService) QueueKoboWiFi(ctx context.Context, pair, book, action string) (int64, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if err := service.requireKoboSession(pair); err != nil {
		return 0, err
	}
	return syncserver.Queue(ctx, service.current, pair, book, action)
}

func (service *LibraryService) CancelKoboWiFi(ctx context.Context, pair string, id int64) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	if err := service.requireKoboSession(pair); err != nil {
		return err
	}
	if err := service.current.CheckAvailable(); err != nil {
		return err
	}
	return storage.CancelKoboRequest(ctx, service.current.DB, pair, id)
}

func (service *LibraryService) RetryKoboWiFi(ctx context.Context, pair string, id int64) (int64, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if err := service.requireKoboSession(pair); err != nil {
		return 0, err
	}
	if err := service.current.CheckAvailable(); err != nil {
		return 0, err
	}
	return storage.RetryKoboSend(ctx, service.current.DB, pair, id)
}

func (service *LibraryService) requireKoboSession(pair string) error {
	if service.wifi == nil || service.wifi.id != pair {
		return errors.New("no active Wi-Fi session for this pairing")
	}
	select {
	case <-service.wifi.done:
		return errors.New("Kobo Wi-Fi server stopped")
	default:
		return nil
	}
}
