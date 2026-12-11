package library

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jsaari97/hylla/internal/books"
	"github.com/jsaari97/hylla/internal/storage"
)

func (library *Library) Tags(ctx context.Context) ([]books.Tag, error) {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.DB == nil {
		return nil, fmt.Errorf("library is closed")
	}
	return storage.ListTags(ctx, library.DB)
}

func (library *Library) changeTags(change func(*sql.DB) error) error {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.DB == nil {
		return fmt.Errorf("library is closed")
	}
	root, err := library.openManagedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	return change(library.DB)
}

func (library *Library) CreateTag(ctx context.Context, name, bookID string) error {
	return library.changeTags(func(db *sql.DB) error { return storage.CreateTag(ctx, db, name, bookID) })
}

func (library *Library) RenameTag(ctx context.Context, id, name string) error {
	return library.changeTags(func(db *sql.DB) error { return storage.RenameTag(ctx, db, id, name) })
}

func (library *Library) DeleteTag(ctx context.Context, id string) error {
	return library.changeTags(func(db *sql.DB) error { return storage.DeleteTag(ctx, db, id) })
}

func (library *Library) SetBookTag(ctx context.Context, bookID, tagID string, assigned bool) error {
	return library.changeTags(func(db *sql.DB) error { return storage.SetBookTag(ctx, db, bookID, tagID, assigned) })
}
