package wifi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

var (
	ErrUSB     = errors.New("Kobo USB power or connection detected")
	ErrSleep   = errors.New("Kobo resumed from sleep")
	ErrStorage = errors.New("cannot confirm uninterrupted access to Kobo storage")
)

// Watch the mount without holding it open during a network wait.
func storageProbe(mount string) (func() error, error) {
	path := filepath.Join(mount, managed.Folder)
	original, err := os.Lstat(path)
	if err != nil || !original.IsDir() {
		return nil, ErrScan
	}
	mount = filepath.Clean(mount)
	initial, err := readState(mount)
	if err != nil {
		return nil, err
	}
	return func() error {
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(original, current) {
			return ErrStorage
		}
		state, err := readState(mount)
		if err != nil {
			return err
		}
		return initial.check(state)
	}, nil
}

// A session checks storage before each change. The background check
// also cancels blocked network reads if the reader becomes unavailable.
type session struct {
	Pairing
	check func() error
}

func (p Pairing) Sync(ctx context.Context, mount string) (string, error) {
	probe, err := storageProbe(mount)
	if err != nil {
		return "", err
	}
	return p.guardedSync(ctx, mount, probe)
}

func (p Pairing) guardedSync(parent context.Context, mount string, probe func() error) (string, error) {
	ctx, cancel := context.WithCancelCause(parent)
	check := func() error {
		if err := probe(); err != nil {
			cancel(err)
		}
		return context.Cause(ctx)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if check() != nil {
					return
				}
			}
		}
	}()
	defer func() {
		cancel(nil)
		<-done
	}()
	s := session{Pairing: p, check: check}
	result, err := s.sync(ctx, mount)
	if cause := context.Cause(ctx); cause != nil {
		return "", cause
	}
	return result, err
}

// Compare the Linux mount ID as well as the path. A remount of the same
// FAT volume can reuse the device and inode numbers.
func onboardMount(data []byte) string {
	var id string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[4] != "/mnt/onboard" {
			continue
		}
		if id != "" || !strings.Contains(","+fields[5]+",", ",rw,") {
			return ""
		}
		id = fields[0]
	}
	return id
}

type readerState struct {
	mountID   string
	power     string
	suspended time.Duration
}

func (s readerState) validate() error {
	if s.mountID == "" {
		return ErrStorage
	}
	switch s.power {
	case "Discharging":
		return nil
	case "Full", "Not charging", "Charging":
		return ErrUSB
	default:
		return ErrStorage
	}
}

func (s readerState) check(current readerState) error {
	if current.mountID != s.mountID {
		return ErrStorage
	}
	// Ignore small differences between the two clock reads.
	if current.suspended-s.suspended > 250*time.Millisecond {
		return ErrSleep
	}
	return nil
}
