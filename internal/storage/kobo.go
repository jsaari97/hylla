package storage

import (
	"context"
	"database/sql"
	"errors"
	"uuid"
)

type KoboRequest struct {
	ID     int64
	BookID string
	Action string
	State  string
	Size   int64
	Digest string
}

// QueueKoboRequest records intent only. A removal still requires proof of
// Wi-Fi ownership and a matching digest before the reader may delete a file.
func QueueKoboRequest(ctx context.Context, db *sql.DB, pairingID, bookID, action string) (int64, error) {
	for _, id := range []string{pairingID, bookID} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id {
			return 0, errors.New("invalid pairing or book ID")
		}
	}
	var id int64
	err := db.QueryRowContext(ctx, `INSERT INTO kobo_requests(pairing_id,book_id,action)
 VALUES(?,?,?) RETURNING id`, pairingID, bookID, action).Scan(&id)
	return id, err
}

// Keep accepted requests visible for reconciliation after a lost reply.
func KoboRequests(ctx context.Context, db *sql.DB, pairingID string) ([]KoboRequest, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,book_id,action,state,COALESCE(size,0),COALESCE(digest,'') FROM kobo_requests WHERE pairing_id=? ORDER BY id`, pairingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var requests []KoboRequest
	for rows.Next() {
		var r KoboRequest
		if err := rows.Scan(&r.ID, &r.BookID, &r.Action, &r.State, &r.Size, &r.Digest); err != nil {
			return nil, err
		}
		requests = append(requests, r)
	}
	return requests, rows.Err()
}

// Acceptance and cancellation compete for the same pending row. Only one
// can succeed. A stale request ID cannot affect a later request.
func AcceptKoboSend(ctx context.Context, db *sql.DB, pairingID string, id, size int64, digest string) error {
	if size <= 0 || !validHash(digest) {
		return errors.New("invalid Kobo transfer metadata")
	}
	return db.QueryRowContext(ctx, `UPDATE kobo_requests SET state='accepted',size=?,digest=?
 WHERE pairing_id=? AND id=? AND action='send' AND state='pending' RETURNING id`, size, digest, pairingID, id).Scan(&id)
}

func CancelKoboRequest(ctx context.Context, db *sql.DB, pairingID string, id int64) error {
	return db.QueryRowContext(ctx, `DELETE FROM kobo_requests
 WHERE pairing_id=? AND id=? AND state='pending' RETURNING id`, pairingID, id).Scan(&id)
}

// RetryKoboSend creates a new request only for the latest failed send.
// An accepted request still needs a scan. Removals require fresh intent.
func RetryKoboSend(ctx context.Context, db *sql.DB, pair string, failed int64) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `INSERT INTO kobo_requests(pairing_id,book_id,action)
 SELECT pairing_id,book_id,'send' FROM kobo_results r
 WHERE pairing_id=? AND request_id=? AND action='send' AND status='failed'
 AND NOT EXISTS (SELECT 1 FROM kobo_inventory i WHERE i.pairing_id=r.pairing_id AND i.book_id=r.book_id)
 AND NOT EXISTS (SELECT 1 FROM kobo_results n WHERE n.pairing_id=r.pairing_id AND n.book_id=r.book_id AND n.request_id>r.request_id)
 RETURNING id`, pair, failed).Scan(&id)
	return id, err
}

type KoboResult struct {
	RequestID int64
	Action    string
	BookID    string
	Status    string
}

func RecentKoboResults(ctx context.Context, db *sql.DB, pair string) ([]KoboResult, error) {
	rows, err := db.QueryContext(ctx, "SELECT request_id,action,book_id,status FROM kobo_results WHERE pairing_id=? ORDER BY request_id DESC LIMIT 20", pair)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []KoboResult
	for rows.Next() {
		var result KoboResult
		if err := rows.Scan(&result.RequestID, &result.Action, &result.BookID, &result.Status); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, rows.Err()
}
