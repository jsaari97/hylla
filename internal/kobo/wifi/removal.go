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
	fmt.Fprintf(mac, "%s/%d/%s/%d/%d", SampleID, o.size, o.digest, inode(info), info.ModTime().UnixNano())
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
	result, err := p.remove(ctx, mount, cmd)
	if err != nil {
		return "", err
	}
	if err := p.report(ctx, mount, result, ""); err != nil {
		return "", fmt.Errorf("sample absent but report failed: %w", err)
	}
	return result, nil
}

func (p Pairing) remove(ctx context.Context, mount string, cmd Removal) (string, error) {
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
	o := offer{cmd.Size, cmd.Digest}
	before, err := dir.Lstat(sampleName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	found, err := o.existing(dir)
	if err != nil {
		return "", err
	}
	if !found {
		return Absent, nil
	}
	if before == nil || !before.Mode().IsRegular() || !hmac.Equal([]byte(cmd.Receipt), []byte(p.receipt(before, o))) {
		return "", errors.New("no matching Wi-Fi transfer")
	}
	if err := managed.Verify(dir); err != nil {
		return "", err
	}
	current, err := dir.Lstat(sampleName)
	if err != nil || !os.SameFile(before, current) || current.Size() != cmd.Size || !current.ModTime().Equal(before.ModTime()) {
		return "", errors.New("sample changed during verification")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := dir.Remove(sampleName); err != nil {
		return "", err
	}
	return Removed, nil
}
