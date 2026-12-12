package kobo

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func find(ctx context.Context) (*device, error) {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	mounts := make([]unix.Statfs_t, n+8)
	n, err = unix.Getfsstat(mounts, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, m := range mounts[:n] {
		path := unix.ByteSliceToString(m.Mntonname[:])
		if filepath.Dir(path) != "/Volumes" || m.Flags&unix.MNT_LOCAL == 0 {
			continue
		}
		paths = append(paths, path)
	}
	return findReader(ctx, paths)
}

func findReader(ctx context.Context, paths []string) (*device, error) {
	var reader *device
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			if reader != nil {
				reader.root.Close()
			}
			return nil, err
		}
		d, err := openDevice(path)
		if err == nil && d == nil {
			continue
		}
		if reader != nil {
			reader.root.Close()
		}
		if err != nil {
			return nil, err
		}
		if reader != nil {
			d.root.Close()
			return nil, errors.New("connect only one Kobo at a time")
		}
		reader = d
	}
	if reader != nil {
		var stat unix.Statfs_t
		if err := unix.Statfs(reader.root.Name(), &stat); err != nil {
			reader.root.Close()
			return nil, err
		}
		reader.status.FreeBytes = stat.Bavail * uint64(stat.Bsize)
	}
	return reader, nil
}

// Publish the complete file without replacing a file created during the copy.
func publish(dir *os.Root, tmp, name string) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	fd := int(f.Fd())
	return unix.RenameatxNp(fd, tmp, fd, name, unix.RENAME_EXCL)
}

func ejectVolume(ctx context.Context, path string) error {
	if err := exec.CommandContext(ctx, "/usr/sbin/diskutil", "eject", path).Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("macOS could not eject the Kobo. Close any files on the reader and try again.")
	}
	return nil
}
