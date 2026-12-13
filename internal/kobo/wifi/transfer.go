package wifi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

// No server-supplied paths or arbitrary library files in this hardware test.
const SampleID = "62de718a-0b66-4a56-b35e-a4ddf5873301"
const sampleName = SampleID + managed.KEPUBSuffix
const (
	Verified = "Verified"
	Present  = "Already verified"
	Idle     = "No pending transfer"
)

type offer struct {
	size       int64
	digest     string
	id, suffix string
}

func (o offer) name() string { return o.id + o.suffix }

func (p Pairing) ReceiveSample(ctx context.Context, mount string) (string, error) {
	if _, err := Scan(ctx, mount); err != nil {
		return "", err
	}
	resp, err := p.request(ctx, http.MethodHead, "/v1/sample", nil)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return Idle, p.Report(ctx, mount)
	}
	o := offer{resp.ContentLength, resp.Header.Get("X-Hylla-SHA256"), SampleID, managed.KEPUBSuffix}
	hash, err := hex.DecodeString(o.digest)
	if resp.StatusCode != http.StatusOK || o.size <= 0 || o.size > 1<<20 || err != nil || len(hash) != sha256.Size {
		return "", errors.New("invalid sample offer")
	}
	dir, err := openBooks(mount)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	result, err := o.receive(ctx, dir, p)
	if err != nil {
		return "", err
	}
	var receipt string
	if result == Verified {
		info, err := dir.Lstat(sampleName)
		if err != nil {
			return "", err
		}
		receipt = p.receipt(info, o)
	}
	if err := p.report(ctx, mount, result, receipt); err != nil {
		return "", fmt.Errorf("book verified but report failed: %w", err)
	}
	return result, nil
}

func (o offer) check(ctx context.Context, dir *os.Root, name string) error {
	info, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != o.size {
		return errors.New("unexpected file type or size")
	}
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return errors.New("book changed")
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(sessionReader{ctx, f}, o.size+1))
	if err != nil {
		return err
	}
	if n != o.size || hex.EncodeToString(sum.Sum(nil)) != o.digest {
		return errors.New("book verification failed")
	}
	return nil
}

// A legacy EPUB and a KEPUB with the same ID are a conflict.
// No operation may choose one of several files with the same ID.
func bookSuffix(dir *os.Root, id string) (string, error) {
	var found string
	for _, ext := range []string{".epub", ".pdf", managed.KEPUBSuffix} {
		_, err := dir.Lstat(id + ext)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if found != "" {
			return "", errors.New("conflicting book files")
		}
		found = ext
	}
	return found, nil
}

func (o offer) existing(ctx context.Context, dir *os.Root) (bool, error) {
	suffix, err := bookSuffix(dir, o.id)
	if err != nil || suffix == "" {
		return false, err
	}
	if suffix != o.suffix {
		return false, errors.New("another book has this ID")
	}
	return true, o.check(ctx, dir, o.name())
}

func (o offer) receive(ctx context.Context, dir *os.Root, p Pairing) (string, error) {
	if found, err := o.existing(ctx, dir); found || err != nil {
		return Present, err
	}
	resp, err := p.request(ctx, http.MethodGet, "/v1/sample", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength != o.size {
		return "", errors.New("unexpected download response")
	}
	return (session{p, ctx.Err}).download(ctx, dir, o, resp.Body)
}

func (s session) download(ctx context.Context, dir *os.Root, o offer, body io.Reader) (string, error) {
	free, err := available(dir)
	if err != nil {
		return "", err
	}
	if err := o.checkSpace(free); err != nil {
		return "", err
	}
	if err := managed.Verify(dir); err != nil {
		return "", err
	}
	if err := s.check(); err != nil {
		return "", err
	}
	tmp := "." + rand.Text() + ".part"
	if err := o.write(ctx, dir, tmp, body); err != nil {
		return "", err
	}
	defer dir.Remove(tmp)
	if found, err := o.existing(ctx, dir); found || err != nil {
		return Present, err
	}
	if err := managed.Verify(dir); err != nil {
		return "", err
	}
	if err := s.check(); err != nil {
		return "", err
	}
	if err := o.publish(ctx, dir, tmp); err != nil {
		return "", err
	}
	return Verified, o.check(ctx, dir, o.name())
}

// Allow space for the exclusive copy on older FAT filesystems and metadata.
func (o offer) checkSpace(free uint64) error {
	if free < uint64(o.size)*2+1<<20 {
		return errors.New("not enough space on Kobo")
	}
	return nil
}

func (o offer) write(ctx context.Context, dir *os.Root, name string, src io.Reader) (err error) {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	created, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	defer func() {
		// The FAT fallback can be writing the final filename. Never unlink
		// another file that took its place during the interrupted copy.
		if err != nil {
			if current, e := dir.Lstat(name); e == nil && os.SameFile(created, current) {
				dir.Remove(name)
			}
		}
	}()
	n, err := io.Copy(f, io.LimitReader(sessionReader{ctx, src}, o.size+1))
	if err == nil && n != o.size {
		err = errors.New("wrong download size")
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return o.check(ctx, dir, name)
}

// Stop long local copies and digest checks when the session monitor
// cancels the network request. This includes the Linux FAT fallback.
type sessionReader struct {
	ctx context.Context
	src io.Reader
}

func (r sessionReader) Read(b []byte) (int, error) {
	if err := context.Cause(r.ctx); err != nil {
		return 0, err
	}
	n, err := r.src.Read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	if cause := context.Cause(r.ctx); cause != nil {
		return 0, cause
	}
	return n, err
}
