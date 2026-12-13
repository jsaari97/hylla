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
	root, err := os.OpenRoot(mount)
	if err != nil {
		return "", err
	}
	defer root.Close()
	dir, err := managed.Open(root, false)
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

func (o offer) check(dir *os.Root, name string) error {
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
	n, err := io.Copy(sum, io.LimitReader(f, o.size+1))
	if err != nil {
		return err
	}
	if n != o.size || hex.EncodeToString(sum.Sum(nil)) != o.digest {
		return errors.New("book verification failed")
	}
	return nil
}

func (o offer) existing(dir *os.Root) (bool, error) {
	for _, ext := range []string{".epub", ".pdf", managed.KEPUBSuffix} {
		if ext == o.suffix {
			continue
		}
		if _, err := dir.Lstat(o.id + ext); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return false, err
			}
			return false, errors.New("another book has this ID")
		}
	}
	if _, err := dir.Lstat(o.name()); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, o.check(dir, o.name())
}

func (o offer) receive(ctx context.Context, dir *os.Root, p Pairing) (string, error) {
	if found, err := o.existing(dir); found || err != nil {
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
	return o.download(ctx, dir, resp.Body)
}

func (o offer) download(ctx context.Context, dir *os.Root, body io.Reader) (string, error) {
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
	tmp := "." + rand.Text() + ".part"
	if err := o.write(dir, tmp, body); err != nil {
		return "", err
	}
	defer dir.Remove(tmp)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if found, err := o.existing(dir); found || err != nil {
		return Present, err
	}
	if err := managed.Verify(dir); err != nil {
		return "", err
	}
	if err := o.publish(dir, tmp); err != nil {
		return "", err
	}
	return Verified, o.check(dir, o.name())
}

// Allow space for the exclusive copy on older FAT filesystems and metadata.
func (o offer) checkSpace(free uint64) error {
	if free < uint64(o.size)*2+1<<20 {
		return errors.New("not enough space on Kobo")
	}
	return nil
}

func (o offer) write(dir *os.Root, name string, src io.Reader) (err error) {
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			dir.Remove(name)
		}
	}()
	n, err := io.Copy(f, io.LimitReader(src, o.size+1))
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
	return o.check(dir, name)
}
