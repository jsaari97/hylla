package library

import (
	"context"
	"fmt"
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

func TestLibraryMigration(t *testing.T) {
	for version := 1; version <= 5; version++ {
		t.Run(fmt.Sprintf("from-%d", version), func(t *testing.T) { testLibraryMigration(t, version) })
	}
}

func testLibraryMigration(t *testing.T, version int) {
	ctx := context.Background()
	lib := newImportLibrary(t)
	imported, err := lib.Import(ctx, sourceFile(t, "original.epub", testEPUB(t, "Original")))
	if err != nil {
		t.Fatal(err)
	}
	downgrade := "ALTER TABLE kobo_scans DROP COLUMN successful_at; ALTER TABLE kobo_results DROP COLUMN report_hash; "
	if version < 5 {
		downgrade += "DROP TABLE kobo_results; "
	}
	if version < 4 {
		downgrade += "DROP TABLE kobo_transfers; DROP TABLE kobo_inventory; DROP TABLE kobo_scans; ALTER TABLE kobo_requests DROP COLUMN size; ALTER TABLE kobo_requests DROP COLUMN digest; "
	}
	if version < 3 {
		downgrade += "DROP TABLE kobo_requests; "
	}
	if version < 2 {
		downgrade += "DROP TABLE book_tags; DROP TABLE tags; "
	}
	if _, err := lib.DB.Exec(downgrade + fmt.Sprintf("PRAGMA user_version=%d", version)); err != nil {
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
	assertSchemaVersion(t, ctx, reopened, 6)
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
