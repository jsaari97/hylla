package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"uuid"

	"github.com/jsaari97/hylla/internal/books"
	"github.com/jsaari97/hylla/internal/storage"
)

const deletions = "tmp/deletions/"

func validBookID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func (library *Library) DeleteBook(ctx context.Context, id string) error {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.DB == nil {
		return fmt.Errorf("library is closed")
	}
	if !validBookID(id) {
		return fmt.Errorf("invalid book ID")
	}
	root, err := library.openManagedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	// A different drive may now occupy the same mount point.
	lock, err := library.lockFile.Stat()
	if err != nil {
		return err
	}
	current, err := root.Lstat("library.lock")
	if err != nil || !os.SameFile(lock, current) {
		return fmt.Errorf("the open library is no longer available")
	}
	book, err := storage.BookByID(ctx, library.DB, id)
	if err != nil {
		return err
	}
	if book.Format != books.FormatEPUB && book.Format != books.FormatPDF {
		return fmt.Errorf("invalid book format")
	}
	if err := root.Mkdir(deletions+id, 0o700); err != nil {
		return fmt.Errorf("prepare book deletion: %w", err)
	}
	err = stageDeletion(root, book)
	if err == nil {
		err = storage.DeleteBook(ctx, library.DB, id)
	}
	if err != nil {
		// Check the actual commit state even if the request was canceled.
		return errors.Join(err, library.resolveDeletion(context.WithoutCancel(ctx), root, id))
	}
	delete(library.metadataChecked, id)
	library.Warnings = slices.DeleteFunc(library.Warnings, func(warning string) bool {
		return strings.HasPrefix(warning, "Book file is missing: ") && strings.HasSuffix(warning, "("+id+"."+string(book.Format)+")")
	})
	if err := finishDeletion(root, id, ""); err != nil {
		library.Warnings = append(library.Warnings, fmt.Sprintf("Book deleted. Reopen the library to remove temporary files: %v", err))
	}
	return nil
}

func stageDeletion(root *os.Root, book books.Book) error {
	id := book.ID
	// A missing file must not prevent removal of its catalog entry.
	for _, source := range []string{
		"books/" + id + "." + string(book.Format),
		"covers/" + id + ".jpg",
		"covers/" + id + ".png",
		"covers/" + id + ".webp",
	} {
		info, err := root.Lstat(source)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot delete non-regular file %q", source)
		}
		if err := root.Rename(source, deletions+id+"/"+path.Base(source)); err != nil {
			return fmt.Errorf("stage book deletion: %w", err)
		}
	}
	return nil
}

func (library *Library) recoverDeletions(ctx context.Context, root *os.Root) error {
	entries, err := fs.ReadDir(root.FS(), "tmp/deletions")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validBookID(entry.Name()) {
			return fmt.Errorf("unsafe deletion directory %q", entry.Name())
		}
		if err := library.resolveDeletion(ctx, root, entry.Name()); err != nil {
			return err
		}
	}
	return nil
}

func (library *Library) resolveDeletion(ctx context.Context, root *os.Root, id string) error {
	book, err := storage.BookByID(ctx, library.DB, id)
	if errors.Is(err, sql.ErrNoRows) {
		return finishDeletion(root, id, "")
	}
	if err != nil {
		return err
	}
	if book.Format != books.FormatEPUB && book.Format != books.FormatPDF {
		return fmt.Errorf("invalid book format")
	}
	return finishDeletion(root, id, book.Format)
}

// An empty format means the database deletion committed. Otherwise restore
// only the staged files, without overwriting files already in the library.
func finishDeletion(root *os.Root, id string, restore books.BookFormat) error {
	dir := deletions + id
	info, err := root.Lstat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("unsafe or unavailable deletion directory %q", dir)
	}
	names, err := regularEntries(root, dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		src := dir + "/" + name
		var dst string
		switch name {
		case id + ".epub", id + ".pdf":
			if restore != "" && name != id+"."+string(restore) {
				return fmt.Errorf("unexpected staged book %q", name)
			}
			dst = "books/" + name
		case id + ".jpg", id + ".png", id + ".webp":
			dst = "covers/" + name
		default:
			return fmt.Errorf("unexpected file in deletion directory %q", name)
		}
		if restore == "" {
			if err := root.Remove(src); err != nil {
				return err
			}
			continue
		}
		if _, err := root.Lstat(dst); err == nil {
			return fmt.Errorf("cannot restore over existing file %q", dst)
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := root.Rename(src, dst); err != nil {
			return err
		}
	}
	return root.Remove(dir)
}
