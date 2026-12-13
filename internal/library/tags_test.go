package library

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jsaari97/hylla/internal/books"
	"github.com/jsaari97/hylla/internal/storage"
)

func TestTags(t *testing.T) {
	ctx := context.Background()
	lib := newImportLibrary(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := lib.Import(ctx, sourceFile(t, "a.epub", testEPUB(t, "First")))
	check(err)
	second, err := lib.Import(ctx, sourceFile(t, "b.epub", testEPUB(t, "Second")))
	check(err)
	a, b := first.Book.ID, second.Book.ID
	check(lib.CreateTag(ctx, " SQL ", a))
	check(lib.CreateTag(ctx, "Tech", ""))
	for _, name := range []string{" sql", "SQL", "   "} {
		if lib.CreateTag(ctx, name, "") == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if lib.CreateTag(ctx, "Invalid", "missing") == nil {
		t.Fatal("assigned to missing book")
	}
	tags, err := lib.Tags(ctx)
	check(err)
	if len(tags) != 2 || tags[0].Name != "SQL" {
		t.Fatalf("unexpected tags: %v", tags)
	}
	sql, tech := tags[0].ID, tags[1].ID
	if lib.RenameTag(ctx, tech, "sql") == nil {
		t.Fatal("accepted duplicate rename")
	}
	check(lib.SetBookTag(ctx, a, tech, true))
	check(lib.SetBookTag(ctx, b, sql, true))
	check(lib.SetBookTag(ctx, b, sql, true))
	check(lib.RenameTag(ctx, sql, "Databases"))
	check(lib.Close())
	lib, err = Open(ctx, lib.Root)
	check(err)
	defer lib.Close()
	stored, err := lib.Books(ctx)
	check(err)
	if len(stored) != 2 {
		t.Fatal(stored)
	}
	for _, book := range stored {
		if len(book.Tags) == 0 || book.Tags[0].Name != "Databases" || (book.ID == a && len(book.Tags) != 2) {
			t.Fatalf("lost tags: %v", book.Tags)
		}
	}
	check(lib.SetBookTag(ctx, a, sql, false))
	updated, err := lib.SetReadingStatus(ctx, a, books.StatusRead)
	check(err)
	if len(updated.Tags) != 1 || updated.Tags[0].ID != tech {
		t.Fatal(updated.Tags)
	}
	check(lib.DeleteBook(ctx, a))
	other, err := storage.BookByID(ctx, lib.DB, b)
	check(err)
	if len(other.Tags) != 1 || other.Tags[0].ID != sql {
		t.Fatal(other.Tags)
	}
	check(lib.DeleteTag(ctx, sql))
	other, err = storage.BookByID(ctx, lib.DB, b)
	check(err)
	if len(other.Tags) != 0 {
		t.Fatal(other.Tags)
	}
	tags, err = lib.Tags(ctx)
	check(err)
	if len(tags) != 1 || tags[0].ID != tech {
		t.Fatal(tags)
	}
	var count int
	check(lib.DB.QueryRow("SELECT count(*) FROM book_tags").Scan(&count))
	if count != 0 {
		t.Fatal("orphaned book tags")
	}
}

func TestTagMigration(t *testing.T) {
	testLibraryMigration(t, "DROP TABLE kobo_requests; DROP TABLE book_tags; DROP TABLE tags; PRAGMA user_version=1")
}

func TestKoboMigration(t *testing.T) {
	testLibraryMigration(t, "DROP TABLE kobo_requests; PRAGMA user_version=2")
}

func TestKoboInventoryMigration(t *testing.T) {
	testLibraryMigration(t, "ALTER TABLE kobo_requests DROP COLUMN size; ALTER TABLE kobo_requests DROP COLUMN digest; PRAGMA user_version=3")
}

func testLibraryMigration(t *testing.T, downgrade string) {
	ctx := context.Background()
	lib := newImportLibrary(t)
	imported, err := lib.Import(ctx, sourceFile(t, "original.epub", testEPUB(t, "Original")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.DB.Exec("DROP TABLE kobo_transfers; DROP TABLE kobo_inventory; DROP TABLE kobo_scans; " + downgrade); err != nil {
		t.Fatal(err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, lib.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	assertSchemaVersion(t, ctx, reopened, 4)
	stored, err := reopened.Books(ctx)
	if err != nil || len(stored) != 1 || stored[0].ID != imported.Book.ID || len(stored[0].Tags) != 0 {
		t.Fatalf("migration: %v %v", stored, err)
	}
	backups, err := filepath.Glob(filepath.Join(lib.Root, "backups", "*.sqlite"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups: %v %v", backups, err)
	}
	db, err := storage.Open(ctx, backups[0])
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var id string
	if err := db.QueryRow("SELECT id FROM books").Scan(&id); err != nil || id != imported.Book.ID {
		t.Fatalf("backup: %s %v", id, err)
	}
}
