package library

import (
	"fmt"
	"os"
	"path/filepath"
	"uuid"

	"github.com/jsaari97/hylla/internal/books"
)

func absoluteRootPath(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("library root path cannot be empty")
	}

	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("get absolute library root path: %w", err)
	}

	return absoluteRoot, nil
}

const (
	booksDir     = "books"
	coversDir    = "covers"
	importsDir   = "tmp/imports"
	deletionsDir = "tmp/deletions"
	recoveryDir  = "tmp/recovery"
	backupsDir   = "backups"
	manifestName = "library.json"
	databaseName = "library.sqlite"
	lockName     = "library.lock"
)

var managedLayout = [...]struct {
	name      string
	directory bool
}{
	{booksDir, true},
	{coversDir, true},
	{"tmp", true},
	{importsDir, true},
	{deletionsDir, true},
	{recoveryDir, true},
	{backupsDir, true},
	{manifestName, false},
	{databaseName, false},
}

func bookName(id string, format books.BookFormat) string {
	return booksDir + "/" + id + "." + string(format)
}

func coverName(id, extension string) string {
	return coversDir + "/" + id + extension
}

func validBookFormat(format books.BookFormat) bool {
	return format == books.FormatEPUB || format == books.FormatPDF
}

func statBookFile(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("book file %q is not a regular file", name)
	}
	return info, nil
}

func openBookFile(root *os.Root, id string, format books.BookFormat) (*os.File, int64, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, 0, err
	}
	if !validBookFormat(format) {
		return nil, 0, fmt.Errorf("invalid book format")
	}
	name := bookName(id, format)
	info, err := statBookFile(root, name)
	if err != nil {
		return nil, 0, err
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	opened, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if !os.SameFile(info, opened) {
		file.Close()
		return nil, 0, fmt.Errorf("book file %q changed while opening", name)
	}
	return file, opened.Size(), nil
}

// openManagedRoot confines all managed file operations to the selected library.
// Managed directories and files must not be symbolic links.
func (library *Library) openManagedRoot() (*os.Root, error) {
	root, err := os.OpenRoot(library.Root)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errLibraryUnavailable, err)
	}
	// Verify that this root still contains the lock held by this library.
	lock, err := library.lockFile.Stat()
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("check library lock: %w", err)
	}
	current, err := root.Lstat(lockName)
	if err != nil || !os.SameFile(lock, current) {
		root.Close()
		return nil, errLibraryUnavailable
	}
	for _, entry := range managedLayout {
		info, err := root.Lstat(entry.name)
		if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			root.Close()
			return nil, fmt.Errorf("library path %q is unavailable or unsafe", entry.name)
		}
		if info.IsDir() != entry.directory {
			root.Close()
			return nil, fmt.Errorf("invalid library path %q", entry.name)
		}
	}
	return root, nil
}
