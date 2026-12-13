package library

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jsaari97/hylla/internal/books"
	"github.com/jsaari97/hylla/internal/storage"
)

func deletionFixture(t *testing.T) (*Library, string, string, string, string) {
	t.Helper()
	l := newImportLibrary(t)
	source := sourceFile(t, "original.epub", epubWithMetadata(t))
	imported, err := l.Import(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	id := imported.Book.ID
	cover := filepath.Join(l.Root, "covers", id+".jpg")
	if err := os.WriteFile(cover, []byte("cover"), 0600); err != nil {
		t.Fatal(err)
	}
	return l, id, source, filepath.Join(l.Root, "books", id+".epub"), cover
}

func checkDeleted(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be absent: %v", p, err)
		}
	}
}

func checkContents(t *testing.T, p string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("file changed: %s: %v", p, err)
	}
}

func TestDeleteBook(t *testing.T) {
	l, id, source, book, cover := deletionFixture(t)
	ctx := t.Context()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteBook(ctx, id); err != nil {
		t.Fatal(err)
	}
	checkDeleted(t, book, cover, filepath.Join(l.Root, deletions, id))
	checkContents(t, source, data)
	if _, err := storage.BookByID(ctx, l.DB, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("book still present: %v", err)
	}
	var count int
	if err := l.DB.QueryRow("SELECT count(*) FROM book_authors WHERE book_id = ?", id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining authors: %d, %v", count, err)
	}
	if _, err := l.Import(ctx, source); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteBookRollback(t *testing.T) {
	l, id, source, book, cover := deletionFixture(t)
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.DB.Exec("CREATE TRIGGER reject_delete BEFORE DELETE ON books BEGIN SELECT RAISE(ABORT, 'blocked'); END"); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteBook(t.Context(), id); err == nil {
		t.Fatal("expected failure")
	}
	checkContents(t, book, data)
	checkContents(t, cover, []byte("cover"))
	checkDeleted(t, filepath.Join(l.Root, deletions, id))
	if b, err := storage.BookByID(t.Context(), l.DB, id); err != nil || len(b.Authors) == 0 {
		t.Fatalf("book not restored: %+v %v", b, err)
	}
}

func TestRecoverDeletion(t *testing.T) {
	for _, state := range []string{"partial", "before commit", "after commit", "conflict", "symlink"} {
		t.Run(state, func(t *testing.T) {
			l, id, source, book, cover := deletionFixture(t)
			ctx := t.Context()
			data, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(l.Root, deletions, id)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			staged := filepath.Join(dir, filepath.Base(book))
			if err := os.Rename(book, staged); err != nil {
				t.Fatal(err)
			}
			if state != "partial" {
				if err := os.Rename(cover, filepath.Join(dir, filepath.Base(cover))); err != nil {
					t.Fatal(err)
				}
			}
			switch state {
			case "after commit":
				if err := storage.DeleteBook(ctx, l.DB, id); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				if err := os.WriteFile(book, []byte("other"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(source, book); err != nil {
					t.Skip(err)
				}
			}
			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(ctx, l.Root)
			if state == "conflict" || state == "symlink" {
				if err == nil {
					reopened.Close()
					t.Fatal("unexpected overwrite")
				}
				checkContents(t, staged, data)
				if state == "conflict" {
					checkContents(t, book, []byte("other"))
				}
				checkContents(t, source, data)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			if len(reopened.WarningMessages()) != 0 {
				t.Fatal(reopened.WarningMessages())
			}
			checkDeleted(t, dir)
			if state == "after commit" {
				checkDeleted(t, book, cover)
				return
			}
			checkContents(t, book, data)
			checkContents(t, cover, []byte("cover"))
		})
	}
}

func TestDeleteRejectsUnsafeCover(t *testing.T) {
	l, id, source, book, cover := deletionFixture(t)
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cover); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, cover); err != nil {
		t.Skip(err)
	}
	if err := l.DeleteBook(t.Context(), id); err == nil {
		t.Fatal("accepted symbolic link")
	}
	checkContents(t, book, data)
	checkContents(t, source, data)
	checkDeleted(t, filepath.Join(l.Root, deletions, id))
}

func TestDeleteMissingPDF(t *testing.T) {
	l := newImportLibrary(t)
	ctx := t.Context()
	source := sourceFile(t, "original.pdf", testPDF())
	imported, err := l.Import(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	id := imported.Book.ID
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.Root, "books", id+".pdf")); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, l.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if len(reopened.WarningMessages()) != 1 {
		t.Fatal(reopened.WarningMessages())
	}
	if err := reopened.DeleteBook(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(reopened.WarningMessages()) != 0 {
		t.Fatal(reopened.WarningMessages())
	}
	checkDeleted(t, filepath.Join(l.Root, "covers", id+".jpg"), filepath.Join(l.Root, deletions, id))
	checkContents(t, source, testPDF())
}

func TestWritesRejectReplacedLibrary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can prevent renaming a directory with open files")
	}
	l, id, source, book, cover := deletionFixture(t)
	ctx := t.Context()
	replacement := filepath.Join(filepath.Dir(l.Root), "replacement")
	other, err := Create(ctx, replacement)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	moved := l.Root + "-moved"
	if err := os.Rename(l.Root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, l.Root); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Import(ctx, source); !errors.Is(err, errLibraryUnavailable) {
		t.Fatalf("import returned %v", err)
	}
	if _, err := l.SetReadingStatus(ctx, id, books.StatusReading); !errors.Is(err, errLibraryUnavailable) {
		t.Fatalf("status update returned %v", err)
	}
	if err := l.DeleteBook(ctx, id); !errors.Is(err, errLibraryUnavailable) {
		t.Fatalf("delete returned %v", err)
	}

	stored, err := storage.BookByID(ctx, l.DB, id)
	if err != nil || stored.ReadingStatus != books.StatusUnread {
		t.Fatalf("original catalog changed: %+v, %v", stored, err)
	}
	checkContents(t, filepath.Join(moved, "covers", filepath.Base(cover)), []byte("cover"))
	if _, err := os.Stat(filepath.Join(moved, "books", filepath.Base(book))); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"books", "tmp/imports", "tmp/deletions"} {
		entries, err := os.ReadDir(filepath.Join(l.Root, dir))
		if err != nil || len(entries) != 0 {
			t.Fatalf("replacement library directory %s changed: %v, %v", dir, entries, err)
		}
	}
}
