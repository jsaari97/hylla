package library

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"

	"github.com/jsaari97/hylla/internal/books"
)

const CurrentFormatVersion = 1

var errLibraryUnavailable = errors.New("the open library is no longer available")

type Manifest struct {
	FormatVersion int    `json:"formatVersion"`
	LibraryID     string `json:"libraryId"`
}

type Library struct {
	Root     string
	DB       *sql.DB
	Warnings []string

	mu              sync.Mutex
	metadataChecked map[string]bool
	missingBooks    map[string]books.Book
	lockFile        *os.File
}

// WarningMessages returns the current library warnings for display.
func (library *Library) WarningMessages() []string {
	library.mu.Lock()
	defer library.mu.Unlock()

	warnings := make([]string, 0, len(library.Warnings)+len(library.missingBooks))
	ids := make([]string, 0, len(library.missingBooks))
	for id := range library.missingBooks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		book := library.missingBooks[id]
		warnings = append(warnings, fmt.Sprintf("Book file is missing: %s (%s.%s)", book.Title, id, book.Format))
	}
	return append(warnings, library.Warnings...)
}

// CheckAvailable checks the managed root before operations that use DB directly.
func (library *Library) CheckAvailable() error {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.DB == nil {
		return errLibraryUnavailable
	}
	root, err := library.openManagedRoot()
	if err != nil {
		return err
	}
	return root.Close()
}
