package kobo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

// KoboRoot.tgz from https://github.com/pgaskin/NickelMenu/releases/tag/v0.6.0
const menuSHA256 = "322ff9aa863860e8f5f7e0b55cae561c54bf95983b9bce1d19819d1225d064af"
const koboConfig = "Kobo eReader.conf"

func menuPackage(path string) ([]byte, error) {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	data, err := readRegular(dir, filepath.Base(path), 8<<20)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != menuSHA256 {
		return nil, errors.New("NickelMenu v0.6.0 SHA-256 mismatch")
	}
	return data, nil
}

// StageMenu requires prior approval. The reader installs the package after ejection.
func StageMenu(ctx context.Context, path string) (string, error) {
	data, err := menuPackage(path)
	if err != nil {
		return "", err
	}
	d, err := find(ctx)
	if err != nil {
		return "", err
	}
	if d == nil {
		return "", errors.New("connect one Kobo with USB")
	}
	defer d.root.Close()
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return d.stageMenu(ctx, data, filepath.Join(base, "Hylla", "Kobo backups"))
}

func (d *device) allowMenu(ctx context.Context) error {
	s, err := d.checkSetup(ctx)
	if err != nil {
		return err
	}
	if problems := s.readerBlockers(); len(problems) > 0 {
		return errors.New(strings.Join(problems, " "))
	}
	if s.MenuDirectory || s.HelperPathOccupied {
		return errors.New("NickelMenu or Hylla files already exist. Check the existing installation")
	}
	return nil
}

func backupConfig(meta *os.Root, parent string) (string, error) {
	dir, err := managed.Directory(meta, "Kobo")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	data, err := readRegular(dir, koboConfig, 4<<20)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("empty Kobo configuration")
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	path, err := os.MkdirTemp(parent, "Before-NickelMenu-")
	if err != nil {
		return "", err
	}
	dest, err := os.OpenRoot(path)
	if err != nil {
		os.Remove(path)
		return "", err
	}
	defer dest.Close()
	if err := writeNew(dest, koboConfig, data, 0600); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

func (d *device) stageMenu(ctx context.Context, data []byte, parent string) (backup string, err error) {
	if err := d.allowMenu(ctx); err != nil {
		return "", err
	}
	meta, err := managed.Directory(d.root, ".kobo")
	if err != nil {
		return "", err
	}
	defer meta.Close()
	backup, err = backupConfig(meta, parent)
	if err != nil {
		return "", err
	}
	if err := d.allowMenu(ctx); err != nil {
		return backup, err
	}
	// A partial copy must never have the firmware update filename.
	tmp := ".hylla-" + rand.Text() + ".part"
	if err := writeNew(meta, tmp, data, 0600); err != nil {
		return backup, err
	}
	return backup, d.finishMenu(ctx, meta, tmp, data)
}

func (d *device) finishMenu(ctx context.Context, meta *os.Root, tmp string, data []byte) (err error) {
	defer func() {
		if err != nil {
			err = errors.Join(err, meta.Remove(tmp))
		}
	}()
	saved, err := readRegular(meta, tmp, int64(len(data)))
	if err != nil {
		return err
	}
	if !bytes.Equal(saved, data) {
		return errors.New("NickelMenu package changed before publication")
	}
	if err = d.allowMenu(ctx); err == nil {
		err = publish(meta, tmp, "KoboRoot.tgz")
	}
	return err
}
