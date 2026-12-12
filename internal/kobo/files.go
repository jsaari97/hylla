package kobo

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

const folder = managed.Folder
const kepubSuffix = managed.KEPUBSuffix

func openDevice(path string) (*device, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil, nil
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, nil
	}
	var found bool
	defer func() {
		if !found {
			root.Close()
		}
	}()
	meta, err := managed.Directory(root, ".kobo")
	if err != nil {
		return nil, nil
	}
	defer meta.Close()
	db, err := meta.Lstat("KoboReader.sqlite")
	if err != nil || !db.Mode().IsRegular() {
		return nil, nil
	}
	data, err := readVersion(meta)
	if err != nil {
		return nil, err
	}
	key := deviceKey(data)
	found = true
	return &device{root: root, status: Status{Name: modelName(data, filepath.Base(path)), Key: key}}, nil
}

func readVersion(meta *os.Root) ([]byte, error) {
	info, err := meta.Lstat("version")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 || info.Size() == 0 {
		return nil, errors.New("invalid Kobo version file")
	}
	return meta.ReadFile("version")
}

// Keep the serial number out of the webview.
func deviceKey(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (d *device) booksDir(create bool) (*os.Root, error) {
	return managed.Open(d.root, create)
}

func (d *device) inspect(ctx context.Context) (Status, error) {
	status := d.status
	dir, err := d.booksDir(false)
	if errors.Is(err, fs.ErrNotExist) {
		return status, nil
	}
	if err != nil {
		return Status{}, err
	}
	defer dir.Close()
	status.Files, err = managed.Files(ctx, dir)
	if err != nil {
		return Status{}, err
	}
	return status, nil
}

func (d *device) checkKey(key string) error {
	if key == "" || key != d.status.Key {
		return errors.New("Kobo changed. Check the connected reader")
	}
	return nil
}

func (d *device) transfer(ctx context.Context, key, path string, remove bool) error {
	if err := d.checkKey(key); err != nil {
		return err
	}
	name := filepath.Base(path)
	if !managed.BookFile(name) {
		return errors.New("invalid book file")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := d.booksDir(!remove)
	if err != nil {
		return err
	}
	defer dir.Close()
	// Prefer an existing plain EPUB for removal. Never overwrite it on send.
	info, err := dir.Lstat(name)
	if base, ok := strings.CutSuffix(name, ".epub"); ok && errors.Is(err, fs.ErrNotExist) {
		name = base + kepubSuffix
		info, err = dir.Lstat(name)
	}
	if remove {
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("invalid Kobo book file")
		}
		return dir.Remove(name)
	}
	if err == nil {
		return errors.New("file already exists on Kobo")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err = src.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("invalid library file")
	}
	if strings.HasSuffix(name, kepubSuffix) {
		converted, err := os.CreateTemp("", "hylla-*.kepub.epub")
		if err != nil {
			return err
		}
		defer os.Remove(converted.Name())
		defer converted.Close()
		if err := ConvertEPUB(ctx, src, info.Size(), converted); err != nil {
			return fmt.Errorf("convert EPUB to KEPUB: %w", err)
		}
		src = converted
		info, err = src.Stat()
		if err != nil {
			return err
		}
	}
	if uint64(info.Size()) > d.status.FreeBytes {
		return errors.New("not enough space on Kobo")
	}
	tmp := "." + uuid.New().String() + ".part"
	out, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	err = copyFile(ctx, out, src, info.Size())
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return publish(dir, tmp, name)
}

func copyFile(ctx context.Context, out *os.File, src io.Reader, size int64) error {
	buf := make([]byte, 128*1024)
	for size > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(src, buf[:min(int64(len(buf)), size)])
		if err != nil {
			return err
		}
		if _, err := out.Write(buf[:n]); err != nil {
			return err
		}
		size -= int64(n)
	}
	return out.Sync()
}
