package wifi

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

var ErrInterrupted = errors.New("unconfirmed Kobo operation")

// A command carries a canonical book ID, never a path. The response body
// contains the book bytes only for a send.
type Command struct {
	Request int64
	Action  string
	Suffix  string
	Removal
}

type Result struct {
	Request int64
	Status  string
	Receipt string
	IDs     []string
}

func (c Command) valid(length int64) bool {
	if c.Request <= 0 || !managed.BookFile(c.ID+".epub") {
		return false
	}
	if c.Action == "check-remove" || c.Action == "check-send" {
		return length == 0 && c.Suffix == "" && c.Receipt == ""
	}
	if c.Size <= 0 || c.Size > 1<<32-1 {
		return false
	}
	if hash, err := hex.DecodeString(c.Digest); err != nil || len(hash) != 32 {
		return false
	}
	switch c.Action {
	case "send":
		return (c.Suffix == managed.KEPUBSuffix || c.Suffix == ".pdf") && length == c.Size && c.Receipt == ""
	case "remove":
		receipt, err := hex.DecodeString(c.Receipt)
		return err == nil && len(receipt) == 32 && length == 0 && c.Suffix == ""
	}
	return false
}

func (p Pairing) Sync(ctx context.Context, mount string) (string, error) {
	inv, err := Scan(ctx, mount)
	if err != nil {
		return "", errors.Join(ErrScan, err)
	}
	data, err := json.Marshal(inv)
	if err != nil {
		return "", err
	}
	transferCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, err := p.request(transferCtx, http.MethodPost, "/v2/sync", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return "Inventory accepted.", p.Report(ctx, mount)
	case http.StatusNoContent:
		return "Inventory accepted.", nil
	case http.StatusOK:
	default:
		return "", ErrInventory
	}
	var c Command
	if json.Unmarshal([]byte(resp.Header.Get("X-Hylla-Command")), &c) != nil || !c.valid(resp.ContentLength) {
		return "", errors.New("invalid sync command")
	}
	status, receipt, opErr := p.apply(transferCtx, mount, c, idleReader{resp.Body, cancel, TransferIdleTimeout})
	resp.Body.Close()
	if opErr != nil {
		status = "failed"
		receipt = ""
	}
	inv, err = Scan(ctx, mount)
	if err != nil {
		return "", errors.Join(ErrScan, err)
	}
	data, err = json.Marshal(Result{c.Request, status, receipt, inv.IDs})
	if err != nil {
		return "", err
	}
	if err := p.sendResult(ctx, data); err != nil {
		return "", err
	}
	if opErr != nil {
		return "", opErr
	}
	switch status {
	case "verified":
		return "Book received. Refresh books.", nil
	case "removed":
		return "Book removed. Refresh books.", nil
	case "absent":
		return "Book already absent.", nil
	default:
		return "Book already present.", nil
	}
}

// A lost acknowledgment can safely repeat the exact report, never the command.
func (p Pairing) sendResult(ctx context.Context, data []byte) error {
	for attempt := 0; attempt < 2; attempt++ {
		ack, err := p.request(ctx, http.MethodPost, "/v2/result", bytes.NewReader(data))
		if err != nil {
			if attempt == 0 && ctx.Err() == nil && !errors.Is(err, ErrAccess) && !errors.Is(err, ErrPairing) {
				continue
			}
			return err
		}
		ack.Body.Close()
		if ack.StatusCode == http.StatusNoContent {
			return nil
		}
		if ack.StatusCode < 500 {
			break
		}
	}
	return ErrInventory
}

// A scan alone cannot establish Wi-Fi ownership. An interrupted send can
// confirm identical content, but only a new download can produce a receipt.
func checkInterrupted(dir *os.Root, c Command) (string, string, error) {
	suffix := ""
	for _, ext := range []string{".pdf", managed.KEPUBSuffix, ".epub"} {
		_, err := dir.Lstat(c.ID + ext)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		if suffix != "" {
			return "", "", errors.New("conflicting book files")
		}
		suffix = ext
	}
	if c.Action == "check-remove" && suffix == "" {
		return "absent", "", nil
	}
	if c.Action == "check-send" && (suffix == ".pdf" || suffix == managed.KEPUBSuffix) && c.Size > 0 && c.Size <= 1<<32-1 {
		o := offer{c.Size, c.Digest, c.ID, suffix}
		return "present", "", o.check(dir, o.name())
	}
	return "", "", ErrInterrupted
}

func (p Pairing) apply(ctx context.Context, mount string, c Command, body io.Reader) (string, string, error) {
	root, err := os.OpenRoot(mount)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	dir, err := managed.Open(root, false)
	if err != nil {
		return "", "", err
	}
	defer dir.Close()
	if c.Action == "check-remove" || c.Action == "check-send" {
		return checkInterrupted(dir, c)
	}
	if c.Action == "remove" {
		suffix := managed.KEPUBSuffix
		if _, err := dir.Lstat(c.ID + ".pdf"); err == nil {
			suffix = ".pdf"
		} else if !os.IsNotExist(err) {
			return "", "", err
		}
		result, err := p.remove(ctx, mount, c.Removal, suffix)
		if result == Absent {
			return "absent", "", err
		}
		return "removed", "", err
	}
	o := offer{c.Size, c.Digest, c.ID, c.Suffix}
	if found, err := o.existing(dir); found || err != nil {
		return "present", "", err
	}
	result, err := o.download(ctx, dir, body)
	if err != nil || result != Verified {
		return "present", "", err
	}
	info, err := dir.Lstat(o.name())
	if err != nil {
		return "", "", err
	}
	return "verified", p.receipt(info, o), nil
}

// Bound each network read separately. Time spent hashing or writing a
// chunk does not use up the next read's idle allowance.
type idleReader struct {
	src     io.Reader
	cancel  context.CancelFunc
	timeout time.Duration
}

func (r idleReader) Read(b []byte) (int, error) {
	timer := time.AfterFunc(r.timeout, r.cancel)
	n, err := r.src.Read(b)
	if !timer.Stop() {
		return n, context.DeadlineExceeded
	}
	return n, err
}
