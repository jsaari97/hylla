package kobo

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

// BackupMenu saves only NickelMenu files. Never copy the Kobo account
// configuration, database or pairing folders into a menu backup.
func BackupMenu(ctx context.Context) (string, error) {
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
	return d.backupMenu(ctx, filepath.Join(base, "Hylla", "Kobo backups"))
}

func (d *device) backupMenu(ctx context.Context, parent string) (string, error) {
	status, err := d.checkSetup(ctx)
	if err != nil {
		return "", err
	}
	if !status.MenuDirectory {
		return "", errors.New("the NickelMenu folder is missing")
	}
	adds, err := managed.Directory(d.root, ".adds")
	if err != nil {
		return "", err
	}
	defer adds.Close()
	menu, err := managed.Directory(adds, "nm")
	if err != nil {
		return "", err
	}
	defer menu.Close()
	entries, err := fs.ReadDir(menu.FS(), ".")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	path, err := os.MkdirTemp(parent, "NickelMenu-")
	if err != nil {
		return "", err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(path)
		}
	}()
	dest, err := os.OpenRoot(path)
	if err != nil {
		return "", err
	}
	defer dest.Close()
	// Bound the total size, including hidden files from macOS.
	remaining := int64(32 << 20)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		name := entry.Name()
		data, err := readRegular(menu, name, remaining)
		if err != nil {
			return "", err
		}
		remaining -= int64(len(data))
		if err := writeNew(dest, name, data, 0600); err != nil {
			return "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	complete = true
	return path, nil
}

func readRegular(menu *os.Root, name string, limit int64) ([]byte, error) {
	info, err := menu.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unexpected USB file type or size")
	}
	f, err := menu.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("USB file changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("USB file size changed")
	}
	return data, nil
}
