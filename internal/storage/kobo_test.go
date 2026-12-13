package storage_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/jsaari97/hylla/internal/storage"
)

func TestKoboRequestLifecycle(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.sqlite")
	open := func() *sql.DB {
		db, err := storage.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := storage.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
		return db
	}
	db := open()
	a, b, book := uuid.New().String(), uuid.New().String(), uuid.New().String()
	queue := func(reader, action string) int64 {
		id, err := storage.QueueKoboRequest(ctx, db, reader, book, action)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := queue(a, "send")
	if _, err := storage.QueueKoboRequest(ctx, db, a, book, "remove"); err == nil {
		t.Fatal("conflicting request")
	}
	if err := storage.CancelKoboRequest(ctx, db, a, first); err != nil {
		t.Fatal(err)
	}
	id := queue(a, "send")
	queue(b, "remove")
	for _, err := range []error{storage.AcceptKoboSend(ctx, db, a, first, 12, testDigest), storage.CancelKoboRequest(ctx, db, b, id)} {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal("stale or foreign request", err)
		}
	}
	if err := storage.AcceptKoboSend(ctx, db, a, id, 12, testDigest); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	defer db.Close()
	if err := storage.CancelKoboRequest(ctx, db, a, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cancelled accepted request", err)
	}
	for _, want := range []struct{ reader, action, state string }{{a, "send", "accepted"}, {b, "remove", "pending"}} {
		rows, err := storage.KoboRequests(ctx, db, want.reader)
		if err != nil || len(rows) != 1 || rows[0].BookID != book || rows[0].Action != want.action || rows[0].State != want.state {
			t.Fatal(rows, err)
		}
	}
}

const testDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const testReceipt = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"

func TestKoboInventory(t *testing.T) {
	ctx := t.Context()
	db := openTestDatabase(t)
	if err := storage.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	pair, other, book := uuid.New().String(), uuid.New().String(), uuid.New().String()
	ids := []string{book}
	if _, err := storage.LastKoboInventory(ctx, db, pair); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if err := storage.SaveKoboInventory(ctx, db, pair, ids); err != nil {
		t.Fatal(err)
	}
	before, err := storage.LastKoboInventory(ctx, db, pair)
	if err != nil || before.ScannedAt.IsZero() {
		t.Fatal(before, err)
	}
	for _, bad := range [][]string{nil, {book, book}, {"bad"}} {
		if err := storage.SaveKoboInventory(ctx, db, pair, bad); err == nil {
			t.Fatal("accepted invalid scan")
		}
	}
	if err := storage.ConfirmKoboSend(ctx, db, pair, []string{}, 1, testReceipt); err == nil {
		t.Fatal("unrequested transfer")
	}
	after, err := storage.LastKoboInventory(ctx, db, pair)
	if err != nil || !after.ScannedAt.Equal(before.ScannedAt) || len(after.IDs) != 1 || after.IDs[0] != book {
		t.Fatal(after, err)
	}
	id, err := storage.QueueKoboRequest(ctx, db, pair, book, "remove")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.AcceptKoboRemoval(ctx, db, pair, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("USB ownership", err)
	}
	if err := storage.CancelKoboRequest(ctx, db, pair, id); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveKoboInventory(ctx, db, other, []string{}); err != nil {
		t.Fatal(err)
	}
	if inv, err := storage.LastKoboInventory(ctx, db, pair); err != nil || len(inv.IDs) != 1 {
		t.Fatal(inv, err)
	}
}

func TestKoboOwnership(t *testing.T) {
	for _, missing := range []bool{false, true} {
		ctx := t.Context()
		path := filepath.Join(t.TempDir(), "lib.sqlite")
		db, err := storage.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := storage.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
		pair, book := uuid.New().String(), uuid.New().String()
		ids := []string{book}
		id, err := storage.QueueKoboRequest(ctx, db, pair, book, "send")
		if err != nil {
			t.Fatal(err)
		}
		if err := storage.ConfirmKoboSend(ctx, db, pair, ids, id, testReceipt); err == nil {
			t.Fatal("unaccepted send")
		}
		if err := storage.AcceptKoboSend(ctx, db, pair, id, 123, testDigest); err != nil {
			t.Fatal(err)
		}
		if err := storage.ConfirmKoboSend(ctx, db, pair, ids, id, ""); err == nil {
			t.Fatal("missing receipt")
		}
		if err := storage.ConfirmKoboSend(ctx, db, pair, []string{}, id, testReceipt); err == nil {
			t.Fatal("absent book")
		}
		if err := storage.ConfirmKoboSend(ctx, db, uuid.New().String(), ids, id, testReceipt); err == nil {
			t.Fatal("foreign report")
		}
		if err := storage.ConfirmKoboSend(ctx, db, pair, ids, id, testReceipt); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db, err = storage.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if inv, err := storage.LastKoboInventory(ctx, db, pair); err != nil || len(inv.IDs) != 1 || inv.IDs[0] != book {
			t.Fatal(inv, err)
		}
		if missing {
			if err := storage.SaveKoboInventory(ctx, db, pair, []string{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := storage.SaveKoboInventory(ctx, db, pair, ids); err != nil {
			t.Fatal(err)
		}
		if requests, err := storage.KoboRequests(ctx, db, pair); err != nil || len(requests) != 0 {
			t.Fatal(requests, err)
		}
		remove, err := storage.QueueKoboRequest(ctx, db, pair, book, "remove")
		if err != nil {
			t.Fatal(err)
		}
		proof, err := storage.AcceptKoboRemoval(ctx, db, pair, remove)
		if missing {
			if !errors.Is(err, sql.ErrNoRows) {
				t.Fatal("inherited old ownership", err)
			}
		} else if err != nil || proof.BookID != book || proof.Size != 123 || proof.Digest != testDigest || proof.Receipt != testReceipt {
			t.Fatal(proof, err)
		}
		if _, err := storage.AcceptKoboRemoval(ctx, db, pair, remove); err == nil {
			t.Fatal("reissued removal")
		}
	}
}

func TestKoboResultReplayPreservesNewerScan(t *testing.T) {
	ctx := t.Context()
	db := openTestDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(storage.Migrate(ctx, db))
	pair, book := uuid.New().String(), uuid.New().String()
	request, err := storage.QueueKoboRequest(ctx, db, pair, book, "send")
	must(err)
	must(storage.AcceptKoboSend(ctx, db, pair, request, 42, testDigest))
	report := func(ids []string) error { return storage.ConfirmKoboSend(ctx, db, pair, ids, request, testReceipt) }
	must(report([]string{book}))
	must(storage.SaveKoboInventory(ctx, db, pair, []string{}))
	before, err := storage.LastKoboInventory(ctx, db, pair)
	must(err)
	must(report([]string{book}))
	if report([]string{}) == nil {
		t.Fatal("accepted conflicting report")
	}
	after, err := storage.LastKoboInventory(ctx, db, pair)
	must(err)
	if len(after.IDs) != 0 || !before.ScannedAt.Equal(after.ScannedAt) || !before.SuccessfulAt.Equal(after.SuccessfulAt) {
		t.Fatal("replayed stale scan", after)
	}
	remove, err := storage.QueueKoboRequest(ctx, db, pair, book, "remove")
	must(err)
	if _, err := storage.AcceptKoboRemoval(ctx, db, pair, remove); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("restored stale receipt", err)
	}
}
