package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/jsaari97/hylla/internal/kobo"
	"github.com/jsaari97/hylla/internal/kobo/managed"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"github.com/jsaari97/hylla/internal/library"
	"github.com/jsaari97/hylla/internal/storage"
)

type queueServer struct {
	lib  *library.Library
	pair string
	mu   sync.Mutex
}

func decodeReport(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

func (s *queueServer) result(w http.ResponseWriter, r *http.Request) {
	var result wifi.Result
	if !decodeReport(w, r, &result) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := storage.FinishKoboRequest(r.Context(), s.lib.DB, s.pair, result.IDs, result.Request, result.Status, result.Receipt); err != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	log.Printf("Request %d %s", result.Request, result.Status)
	w.WriteHeader(http.StatusNoContent)
}

func (s *queueServer) sync(w http.ResponseWriter, r *http.Request) {
	var inv wifi.Inventory
	if !decodeReport(w, r, &inv) || inv.Result != "" || inv.Receipt != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !s.mu.TryLock() {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer s.mu.Unlock()
	ctx := r.Context()
	db := s.lib.DB
	if err := storage.SaveKoboInventory(ctx, db, s.pair, inv.IDs); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	requests, err := storage.KoboRequests(ctx, db, s.pair)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	for _, q := range requests {
		if q.State == "accepted" {
			// Never reissue a write. Ask the reader to check the current file
			// against the original offer, even if the library book has changed.
			cmd := wifi.Command{Request: q.ID, Action: "check-" + q.Action, Removal: wifi.Removal{ID: q.BookID, Size: q.Size, Digest: q.Digest}}
			writeCommand(w, cmd, nil)
			return
		}
		cmd := wifi.Command{Request: q.ID, Action: q.Action, Removal: wifi.Removal{ID: q.BookID}}
		var file *os.File
		if q.Action == "remove" {
			proof, err := storage.AcceptKoboRemoval(ctx, db, s.pair, q.ID)
			if errors.Is(err, sql.ErrNoRows) {
				log.Printf("Request %d has no current Wi-Fi receipt. Check or cancel it.", q.ID)
				w.WriteHeader(http.StatusConflict)
				return
			}
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			cmd.Size, cmd.Digest, cmd.Receipt = proof.Size, proof.Digest, proof.Receipt
		} else {
			file, err = prepareBook(ctx, s.lib, &cmd)
			if err != nil {
				log.Printf("Cannot prepare request %d. Check the library book.", q.ID)
				w.WriteHeader(http.StatusConflict)
				return
			}
			defer file.Close()
			defer os.Remove(file.Name())
			if err := storage.AcceptKoboSend(ctx, db, s.pair, q.ID, cmd.Size, cmd.Digest); err != nil {
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		writeCommand(w, cmd, file)
		return
	}
	if err := storage.MarkKoboIdle(ctx, db, s.pair); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeCommand(w http.ResponseWriter, cmd wifi.Command, file *os.File) {
	data, err := json.Marshal(cmd)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Hylla-Command", string(data))
	w.Header().Set("Content-Type", "application/octet-stream")
	if file == nil {
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(cmd.Size, 10))
	if _, err := io.Copy(w, file); err != nil {
		log.Printf("Request %d interrupted", cmd.Request)
	}
}

// Resolve only a queued catalog ID. Hash and serve the same private snapshot.
func prepareBook(ctx context.Context, lib *library.Library, cmd *wifi.Command) (*os.File, error) {
	path, err := lib.BookPath(ctx, cmd.ID)
	if err != nil {
		return nil, err
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errors.New("invalid library file")
	}
	src, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil || !os.SameFile(before, info) {
		return nil, errors.New("library book changed")
	}
	dst, err := os.CreateTemp("", "hylla-sync-*")
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			dst.Close()
			os.Remove(dst.Name())
		}
	}()
	switch filepath.Ext(path) {
	case ".epub":
		cmd.Suffix = managed.KEPUBSuffix
		err = kobo.ConvertEPUB(ctx, src, info.Size(), dst)
	case ".pdf":
		cmd.Suffix = ".pdf"
		_, err = io.Copy(dst, src)
	default:
		return nil, errors.New("unsupported format")
	}
	if err != nil {
		return nil, err
	}
	if _, err := dst.Seek(0, 0); err != nil {
		return nil, err
	}
	h := sha256.New()
	cmd.Size, err = io.Copy(h, dst)
	if err != nil {
		return nil, err
	}
	if cmd.Size <= 0 || cmd.Size > 1<<32-1 {
		return nil, errors.New("invalid file size")
	}
	cmd.Digest = fmt.Sprintf("%x", h.Sum(nil))
	if _, err := dst.Seek(0, 0); err != nil {
		return nil, err
	}
	ready = true
	return dst, nil
}

func queueInput(lib *library.Library, pair string, in io.Reader) {
	ctx := context.Background()
	log.Print("Commands: books, send BOOK_ID, remove BOOK_ID, cancel REQUEST_ID, retry REQUEST_ID, list, results")
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 1 && fields[0] == "books" {
			books, err := storage.ListBooks(ctx, lib.DB)
			if err != nil {
				log.Print("Cannot read books")
				continue
			}
			for _, b := range books {
				log.Printf("%s %q", b.ID, b.Title)
			}
			continue
		}
		if len(fields) == 1 && fields[0] == "results" {
			if err := showResults(ctx, lib.DB, pair); err != nil {
				log.Print("Cannot read results")
			}
			continue
		}
		if len(fields) == 1 && fields[0] == "list" {
			requests, err := storage.KoboRequests(ctx, lib.DB, pair)
			if err != nil {
				log.Print("Cannot read requests")
				continue
			}
			for _, r := range requests {
				log.Printf("%d %s %s %s", r.ID, r.Action, r.BookID, r.State)
			}
			continue
		}
		if len(fields) != 2 {
			log.Print("Invalid command")
			continue
		}
		switch fields[0] {
		case "send", "remove":
			if fields[0] == "send" {
				if _, err := lib.BookPath(ctx, fields[1]); err != nil {
					log.Print("Book unavailable")
					continue
				}
			} else {
				var owned int
				if err := lib.DB.QueryRowContext(ctx, "SELECT 1 FROM kobo_transfers WHERE pairing_id=? AND book_id=?", pair, fields[1]).Scan(&owned); err != nil {
					log.Print("No verified Wi-Fi transfer")
					continue
				}
			}
			id, err := storage.QueueKoboRequest(ctx, lib.DB, pair, fields[1], fields[0])
			if err != nil {
				log.Print("Cannot queue request")
				continue
			}
			log.Printf("Queued request %d", id)
		case "retry":
			failed, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				log.Print("Invalid request ID")
				continue
			}
			id, err := storage.RetryKoboSend(ctx, lib.DB, pair, failed)
			if err != nil {
				log.Print("Retry requires a failed send and an absent book.")
				continue
			}
			log.Printf("Queued request %d", id)
		case "cancel":
			id, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || storage.CancelKoboRequest(ctx, lib.DB, pair, id) != nil {
				log.Print("No matching pending request")
				continue
			}
			log.Printf("Cancelled request %d", id)
		default:
			log.Print("Invalid command")
		}
	}
}

func showResults(ctx context.Context, db *sql.DB, pair string) error {
	rows, err := db.QueryContext(ctx, "SELECT request_id,action,book_id,status FROM kobo_results WHERE pairing_id=? ORDER BY request_id DESC LIMIT 20", pair)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var action, book, status string
		if err := rows.Scan(&id, &action, &book, &status); err != nil {
			return err
		}
		log.Printf("%d %s %s %s", id, action, book, status)
	}
	return rows.Err()
}
