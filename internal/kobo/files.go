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
)

const folder = "Hylla"

func directory(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", name)
	}
	dir, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		dir.Close()
		return nil, fmt.Errorf("%s changed", name)
	}
	return dir, nil
}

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
	meta, err := directory(root, ".kobo")
	if err != nil {
		return nil, nil
	}
	defer meta.Close()
	db, err := meta.Lstat("KoboReader.sqlite")
	if err != nil || !db.Mode().IsRegular() {
		return nil, nil
	}
	version, err := meta.Lstat("version")
	if err != nil {
		return nil, err
	}
	if !version.Mode().IsRegular() || version.Size() > 4096 || version.Size() == 0 {
		return nil, errors.New("invalid Kobo version file")
	}
	data, err := meta.ReadFile("version")
	if err != nil {
		return nil, err
	}
	// Keep the serial number out of the webview.
	key := fmt.Sprintf("%x", sha256.Sum256(data))
	found = true
	return &device{root: root, status: Status{Name: modelName(data, filepath.Base(path)), Key: key}}, nil
}

func bookFile(name string) bool {
	ext := filepath.Ext(name)
	if ext != ".epub" && ext != ".pdf" {
		return false
	}
	id := strings.TrimSuffix(name, ext)
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// Never adopt a pre-existing directory just because its name matches.
func (d *device) booksDir(create bool) (*os.Root, error) {
	created := false
	if create {
		err := d.root.Mkdir(folder, 0755)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		created = err == nil
	}
	dir, err := directory(d.root, folder)
	if err != nil {
		return nil, err
	}
	const marker = ".hylla"
	const signature = "Hylla USB v1"
	if created {
		if err := dir.WriteFile(marker, []byte(signature), 0644); err != nil {
			dir.Close()
			d.root.Remove(folder)
			return nil, err
		}
	}
	info, err := dir.Lstat(marker)
	if err == nil && info.Mode().IsRegular() && info.Size() == int64(len(signature)) {
		if data, err := dir.ReadFile(marker); err == nil && string(data) == signature {
			return dir, nil
		}
	}
	dir.Close()
	return nil, errors.New("cannot verify the Hylla folder on this Kobo")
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
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return Status{}, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return Status{}, err
		}
		name := libraryName(entry.Name())
		if entry.Type().IsRegular() && bookFile(name) {
			status.Files = append(status.Files, name)
		}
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
	if !bookFile(name) {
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
		if err := convertEPUB(ctx, src, info.Size(), converted); err != nil {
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
