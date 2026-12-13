package main

import (
	"context"
	"errors"

	"github.com/jsaari97/hylla/internal/kobo"
)

var errKoboEjectDuringSync = errors.New("wait for Kobo Wi-Fi sync to finish before ejecting")

func (service *LibraryService) GetKobo(ctx context.Context) (kobo.Status, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	return kobo.Inspect(ctx)
}

func (service *LibraryService) EjectKobo(ctx context.Context, key string) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	if s := service.wifi; s != nil {
		if !s.gate.TryLock() {
			return errKoboEjectDuringSync
		}
		defer s.gate.Unlock()
	}
	return kobo.Eject(ctx, key)
}

func (service *LibraryService) SendToKobo(ctx context.Context, key, id string) error {
	return service.transferKobo(ctx, key, id, false)
}

func (service *LibraryService) RemoveFromKobo(ctx context.Context, key, id string) error {
	return service.transferKobo(ctx, key, id, true)
}

func (service *LibraryService) transferKobo(ctx context.Context, key, id string, remove bool) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.current == nil {
		return errors.New("open a library first")
	}
	// Do not write to a mounted reader during a paired request. The
	// reader also checks its own power and mount state between requests.
	if s := service.wifi; s != nil {
		if !s.gate.TryLock() {
			return errors.New("wait for Kobo Wi-Fi sync to finish before a USB transfer")
		}
		defer s.gate.Unlock()
	}
	path, err := service.current.BookPath(ctx, id)
	if err != nil {
		return err
	}
	return kobo.Transfer(ctx, key, path, remove)
}
