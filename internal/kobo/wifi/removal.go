package wifi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

const Removed = "Sample removed"
const Absent = "Sample already absent"

type Removal struct {
	ID      string `json:"id"`
	Size    int64  `json:"size"`
	Digest  string `json:"sha256"`
	Receipt string `json:"receipt"`
}

// Bind the transfer to this pairing and this file instance. A replacement
// with identical bytes but a different inode or timestamp must also fail.
func (p Pairing) receipt(info os.FileInfo, o offer) string {
	mac := hmac.New(sha256.New, []byte(p.Key))
	fmt.Fprintf(mac, "%s/%d/%s/%d/%d", o.name(), o.size, o.digest, inode(info), info.ModTime().UnixNano())
	return hex.EncodeToString(mac.Sum(nil))
}

func (p Pairing) SyncSample(ctx context.Context, mount string) (string, error) {
	if _, err := Scan(ctx, mount); err != nil {
		return "", err
	}
	resp, err := p.request(ctx, http.MethodPost, "/v1/removal", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return p.ReceiveSample(ctx, mount)
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("removal request failed")
	}
	var cmd Removal
	dec := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&cmd) != nil || dec.Decode(new(any)) != io.EOF || cmd.ID != SampleID || cmd.Size <= 0 || cmd.Size > 1<<20 || cmd.Receipt == "" {
		return "", errors.New("invalid sample removal")
	}
	dir, err := openBooks(mount)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	result, err := (session{p, ctx.Err}).remove(ctx, dir, cmd, managed.KEPUBSuffix)
	if err != nil {
		return "", err
	}
	if err := p.report(ctx, mount, result, ""); err != nil {
		return "", fmt.Errorf("sample absent but report failed: %w", err)
	}
	return result, nil
}

func (s session) remove(ctx context.Context, dir *os.Root, cmd Removal, expectedSuffix string) (string, error) {
	suffix, err := bookSuffix(dir, cmd.ID)
	if err != nil {
		return "", err
	}
	if suffix == "" {
		return Absent, nil
	}
	if expectedSuffix != "" && suffix != expectedSuffix {
		return "", errors.New("unexpected book format")
	}
	if suffix != managed.KEPUBSuffix && suffix != ".pdf" {
		return "", errors.New("cannot remove a legacy EPUB")
	}
	o := offer{cmd.Size, cmd.Digest, cmd.ID, suffix}
	before, err := dir.Lstat(o.name())
	if err != nil {
		return "", err
	}
	if err := o.check(ctx, dir, o.name()); err != nil {
		return "", err
	}
	if !before.Mode().IsRegular() || !hmac.Equal([]byte(cmd.Receipt), []byte(s.receipt(before, o))) {
		return "", errors.New("no matching Wi-Fi transfer")
	}
	if err := managed.Verify(dir); err != nil {
		return "", err
	}
	current, err := dir.Lstat(o.name())
	if err != nil || !os.SameFile(before, current) || current.Size() != cmd.Size || !current.ModTime().Equal(before.ModTime()) {
		return "", errors.New("book changed during verification")
	}
	if err := s.check(); err != nil {
		return "", err
	}
	if err := dir.Remove(o.name()); err != nil {
		return "", err
	}
	return Removed, nil
}
