package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"uuid"
)

type KoboInventory struct {
	ScannedAt    time.Time
	SuccessfulAt time.Time
	IDs          []string
}

type KoboTransfer struct {
	BookID          string
	Size            int64
	Digest, Receipt string
}

func validHash(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// A missing scan returns sql.ErrNoRows. An empty complete scan returns an empty list.
func LastKoboInventory(ctx context.Context, db *sql.DB, pair string) (KoboInventory, error) {
	rows, err := db.QueryContext(ctx, `SELECT scanned_at,successful_at,book_id FROM kobo_scans
 LEFT JOIN kobo_inventory USING(pairing_id) WHERE pairing_id=? ORDER BY book_id`, pair)
	if err != nil {
		return KoboInventory{}, err
	}
	defer rows.Close()
	var inv KoboInventory
	for rows.Next() {
		var stamp int64
		var success sql.NullInt64
		var book sql.NullString
		if err := rows.Scan(&stamp, &success, &book); err != nil {
			return KoboInventory{}, err
		}
		if inv.IDs == nil {
			inv.ScannedAt = time.Unix(0, stamp).UTC()
			if success.Valid {
				inv.SuccessfulAt = time.Unix(0, success.Int64).UTC()
			}
			inv.IDs = []string{}
		}
		if book.Valid {
			inv.IDs = append(inv.IDs, book.String)
		}
	}
	if err := rows.Err(); err != nil {
		return KoboInventory{}, err
	}
	if inv.IDs == nil {
		return KoboInventory{}, sql.ErrNoRows
	}
	return inv, nil
}

// SaveKoboInventory accepts only complete scans from the authenticated reader.
func SaveKoboInventory(ctx context.Context, db *sql.DB, pair string, ids []string) error {
	return saveScan(ctx, db, pair, ids, 0, "", "")
}

// ConfirmKoboSend is for a verified new transfer only. The reader's receipt
// binds the file instance. Size and digest come from the desktop offer.
func ConfirmKoboSend(ctx context.Context, db *sql.DB, pair string, ids []string, request int64, receipt string) error {
	if request <= 0 || !validHash(receipt) {
		return errors.New("invalid Kobo transfer confirmation")
	}
	return saveScan(ctx, db, pair, ids, request, "verified", receipt)
}

// FinishKoboRequest commits the result and the complete follow-up scan together.
func FinishKoboRequest(ctx context.Context, db *sql.DB, pair string, ids []string, request int64, status, receipt string) error {
	if status == "verified" {
		return ConfirmKoboSend(ctx, db, pair, ids, request, receipt)
	}
	if request <= 0 || receipt != "" || strings.ContainsRune(status, 0) {
		return errors.New("invalid Kobo result")
	}
	return saveScan(ctx, db, pair, ids, request, status, "")
}

func saveScan(ctx context.Context, db *sql.DB, pair string, ids []string, request int64, status, receipt string) error {
	parsed, err := uuid.Parse(pair)
	if err != nil || parsed.String() != pair || ids == nil {
		return errors.New("invalid Kobo scan")
	}
	for i, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id || (i > 0 && ids[i-1] >= id) {
			return errors.New("invalid Kobo inventory ID or order")
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var fingerprint []byte
	if request != 0 {
		// All fields are fixed vocabulary, hex or canonical UUIDs. Include the
		// full scan so a changed report cannot overwrite a committed result.
		h := sha256.New()
		for _, field := range []string{status, receipt} {
			io.WriteString(h, field+"\x00")
		}
		for _, id := range ids {
			io.WriteString(h, id)
		}
		fingerprint = h.Sum(nil)
		var saved []byte
		err := tx.QueryRowContext(ctx, "SELECT report_hash FROM kobo_results WHERE pairing_id=? AND request_id=?", pair, request).Scan(&saved)
		if err == nil {
			if bytes.Equal(saved, fingerprint) {
				return nil
			}
			return errors.New("conflicting Kobo result")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM kobo_inventory WHERE pairing_id=?", pair); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO kobo_inventory(pairing_id,book_id) VALUES (?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, id := range ids {
		if _, err := stmt.ExecContext(ctx, pair, id); err != nil {
			return err
		}
	}
	// A pending removal is already satisfied if the complete scan shows
	// the owned file disappeared. Never send a delete for a later replacement.
	if _, err := tx.ExecContext(ctx, `INSERT INTO kobo_results(request_id,pairing_id,book_id,action,status,completed_at)
 SELECT id,pairing_id,book_id,action,'absent',? FROM kobo_requests
 JOIN kobo_transfers USING(pairing_id,book_id)
 WHERE pairing_id=? AND action='remove' AND state='pending'
 AND book_id NOT IN (SELECT book_id FROM kobo_inventory WHERE pairing_id=?)`, time.Now().UnixNano(), pair, pair); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kobo_requests WHERE pairing_id=? AND state='pending' AND action='remove'
 AND id IN (SELECT request_id FROM kobo_results WHERE pairing_id=? AND status='absent')`, pair, pair); err != nil {
		return err
	}
	// Losing sight of a file invalidates its receipt. A later USB copy with
	// the same ID cannot inherit ownership.
	if _, err := tx.ExecContext(ctx, `DELETE FROM kobo_transfers WHERE pairing_id=?
 AND book_id NOT IN (SELECT book_id FROM kobo_inventory WHERE pairing_id=?)`, pair, pair); err != nil {
		return err
	}
	if status == "verified" {
		var confirmed int64
		err := tx.QueryRowContext(ctx, `INSERT INTO kobo_transfers(pairing_id,book_id,request_id,size,digest,receipt)
 SELECT pairing_id,book_id,id,size,digest,? FROM kobo_requests JOIN kobo_inventory USING(pairing_id,book_id)
 WHERE pairing_id=? AND id=? AND action='send' AND state='accepted'
 RETURNING request_id`, receipt, pair, request).Scan(&confirmed)
		if err != nil {
			return err
		}
	}
	if request != 0 {
		// A receipt cannot finish a removal, and an absent book cannot confirm a send.
		var action, book string
		if err := tx.QueryRowContext(ctx, "DELETE FROM kobo_requests WHERE pairing_id=? AND id=? AND state='accepted' RETURNING action,book_id", pair, request).Scan(&action, &book); err != nil {
			return err
		}
		present := slices.Contains(ids, book)
		switch status {
		case "verified", "present":
			if action != "send" || !present {
				return errors.New("inconsistent Kobo send result")
			}
		case "removed", "absent":
			if action != "remove" || present {
				return errors.New("inconsistent Kobo removal result")
			}
		case "failed":
		default:
			return errors.New("unknown Kobo result")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO kobo_results(request_id,pairing_id,book_id,action,status,completed_at,report_hash) VALUES(?,?,?,?,?,?,?)", request, pair, book, action, status, time.Now().UnixNano(), fingerprint); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO kobo_scans(pairing_id,scanned_at) VALUES(?,?)
 ON CONFLICT(pairing_id) DO UPDATE SET scanned_at=excluded.scanned_at`, pair, time.Now().UnixNano()); err != nil {
		return err
	}
	if request != 0 && status != "failed" {
		if _, err := tx.ExecContext(ctx, markKoboSuccess, pair); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const markKoboSuccess = "UPDATE kobo_scans SET successful_at=scanned_at WHERE pairing_id=?"

// MarkKoboIdle completes a sync that issued no command.
func MarkKoboIdle(ctx context.Context, db *sql.DB, pair string) error {
	_, err := db.ExecContext(ctx, markKoboSuccess, pair)
	return err
}

// AcceptKoboRemoval requires both explicit intent and current ownership.
// The reader must still verify the digest and receipt before deleting.
func AcceptKoboRemoval(ctx context.Context, db *sql.DB, pair string, id int64) (KoboTransfer, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return KoboTransfer{}, err
	}
	defer tx.Rollback()
	var t KoboTransfer
	if err := tx.QueryRowContext(ctx, `UPDATE kobo_requests SET state='accepted'
 WHERE pairing_id=? AND id=? AND action='remove' AND state='pending' RETURNING book_id`, pair, id).Scan(&t.BookID); err != nil {
		return KoboTransfer{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT size,digest,receipt FROM kobo_transfers WHERE pairing_id=? AND book_id=?`, pair, t.BookID).Scan(&t.Size, &t.Digest, &t.Receipt); err != nil {
		return KoboTransfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return KoboTransfer{}, err
	}
	return t, nil
}
