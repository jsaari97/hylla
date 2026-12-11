package library

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/jsaari97/hylla/internal/books"
	"github.com/jsaari97/hylla/internal/storage"
)

// BookPath resolves a catalog ID to the managed copy, never the import source.
func (library *Library) BookPath(ctx context.Context, id string) (string, error) {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.DB == nil {
		return "", fmt.Errorf("library is closed")
	}
	if !validBookID(id) {
		return "", fmt.Errorf("invalid book ID")
	}
	book, err := storage.BookByID(ctx, library.DB, id)
	if err != nil {
		return "", err
	}
	if book.Format != books.FormatEPUB && book.Format != books.FormatPDF {
		return "", fmt.Errorf("invalid book format")
	}
	root, err := library.openManagedRoot()
	if err != nil {
		return "", err
	}
	defer root.Close()
	name := "books/" + id + "." + string(book.Format)
	info, err := root.Lstat(name)
	if err != nil {
		return "", fmt.Errorf("locate book: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("book is not a regular file")
	}
	return filepath.Join(library.Root, name), nil
}
