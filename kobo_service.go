package main

import (
	"context"
	"errors"

	"github.com/jsaari97/hylla/internal/kobo"
)

func (service *LibraryService) GetKobo(ctx context.Context) (kobo.Status, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	return kobo.Inspect(ctx)
}

func (service *LibraryService) EjectKobo(ctx context.Context, key string) error {
	service.mu.Lock()
	defer service.mu.Unlock()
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
	path, err := service.current.BookPath(ctx, id)
	if err != nil {
		return err
	}
	return kobo.Transfer(ctx, key, path, remove)
}
