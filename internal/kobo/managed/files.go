// Package managed defines the book folder shared by USB and the reader.
package managed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"uuid"
)

const Folder = "Hylla"
const marker = ".hylla"
const signature = "Hylla USB v1"

func Directory(root *os.Root, name string) (*os.Root, error) {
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

const KEPUBSuffix = ".kepub.epub"

// Report library filenames so the shelf matches both old EPUBs and KEPUBs.
func libraryName(name string) string {
	if base, ok := strings.CutSuffix(name, KEPUBSuffix); ok {
		return base + ".epub"
	}
	return name
}

func BookFile(name string) bool {
	ext := filepath.Ext(name)
	if ext != ".epub" && ext != ".pdf" {
		return false
	}
	id := strings.TrimSuffix(name, ext)
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// Never adopt a pre-existing directory just because its name matches.
func Open(root *os.Root, create bool) (*os.Root, error) {
	created := false
	if create {
		err := root.Mkdir(Folder, 0755)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		created = err == nil
	}
	dir, err := Directory(root, Folder)
	if err != nil {
		return nil, err
	}

	if created {
		if err := dir.WriteFile(marker, []byte(signature), 0644); err != nil {
			dir.Close()
			root.Remove(Folder)
			return nil, err
		}
	}
	if err := Verify(dir); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

// Verify checks the marker again before publishing a download.
func Verify(dir *os.Root) error {
	info, err := dir.Lstat(marker)
	if err == nil && info.Mode().IsRegular() && info.Size() == int64(len(signature)) {
		if data, err := dir.ReadFile(marker); err == nil && string(data) == signature {
			return nil
		}
	}
	return errors.New("cannot verify the Hylla folder on this Kobo")
}

func Files(ctx context.Context, dir *os.Root) ([]string, error) {
	var files []string
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := libraryName(entry.Name())
		if entry.Type().IsRegular() && BookFile(name) {
			files = append(files, name)
		}
	}
	return files, ctx.Err()
}
