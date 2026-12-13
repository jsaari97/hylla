//go:build linux || darwin

package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
	"golang.org/x/sys/unix"
)

const (
	busy        = "Sync in progress. Wait before you refresh books or connect USB."
	interrupted = "Sync interrupted. Sync again to check the book."
	noStatus    = "No sync result for this pairing."
	statusError = "Cannot read or save the sync status."
)

// Keep the lock and the last menu message off the USB volume. The kernel
// releases the lock even if the worker is killed. Never store pairing data.
func menuSync(path, mount string, statusOnly bool) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return message(wifi.ErrPairing)
	}
	name := filepath.Join(os.TempDir(), fmt.Sprintf("hylla-%x.status", sha256.Sum256(data)))
	flags := os.O_RDWR | os.O_CREATE
	if statusOnly {
		flags = os.O_RDONLY
	}
	f, err := os.OpenFile(name, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if statusOnly && os.IsNotExist(err) {
		return noStatus
	}
	if err != nil {
		return statusError
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return statusError
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return statusError
	}
	err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return busy
	}
	if err != nil {
		return statusError
	}
	if statusOnly {
		saved, err := io.ReadAll(io.LimitReader(f, 512))
		if err != nil {
			return statusError
		}
		if len(saved) <= sha256.Size || len(saved) == 512 {
			return interrupted
		}
		mac := hmac.New(sha256.New, data)
		mac.Write(saved[sha256.Size:])
		if !hmac.Equal(saved[:sha256.Size], mac.Sum(nil)) {
			return interrupted
		}
		return string(saved[sha256.Size:])
	}
	if err := f.Truncate(0); err != nil {
		return statusError
	}
	result, err := runPaired(data, mount, false, false)
	if err != nil {
		result = message(err)
	}
	// Never display arbitrary or partially written temporary file contents.
	mac := hmac.New(sha256.New, data)
	mac.Write([]byte(result))
	if _, err := f.Write(append(mac.Sum(nil), result...)); err != nil {
		return statusError
	}
	return result
}
