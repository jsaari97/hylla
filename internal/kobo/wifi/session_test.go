package wifi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

func TestReaderState(t *testing.T) {
	mounts := "22 1 0:4 / / rw - rootfs rootfs rw\n33 22 179:3 / /mnt/onboard rw,noatime - vfat /dev/mmcblk0p3 rw\n"
	if onboardMount([]byte(mounts)) != "33" {
		t.Fatal("missing onboard mount")
	}
	for _, bad := range []string{"", mounts + mounts, "33 22 179:3 / /mnt/onboard ro - vfat device ro"} {
		if onboardMount([]byte(bad)) != "" {
			t.Fatal("unsafe mount")
		}
	}
	initial := readerState{"33", "Discharging", time.Second}
	for _, tc := range []struct {
		state readerState
		want  error
	}{
		{initial, nil},
		{readerState{"33", "Charging", time.Second}, ErrUSB},
		{readerState{"33", "Full", time.Second}, ErrUSB},
		{readerState{"33", "Not charging", time.Second}, ErrUSB},
		{readerState{"33", "", time.Second}, ErrStorage},
		{readerState{"34", "Discharging", time.Second}, ErrStorage},
		{readerState{"33", "Discharging", 2 * time.Second}, ErrSleep},
	} {
		err := tc.state.validate()
		if err == nil {
			err = initial.check(tc.state)
		}
		if !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
}

func markedFolder(t *testing.T, mount string) string {
	t.Helper()
	dir := filepath.Join(mount, managed.Folder)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInterruptedSession(t *testing.T) {
	for _, reason := range []error{ErrSleep, ErrUSB, ErrStorage} {
		t.Run(reason.Error(), func(t *testing.T) {
			root := t.TempDir()
			dir := markedFolder(t, root)
			var stop atomic.Bool
			probe, err := storageProbe(root)
			if err != nil {
				t.Fatal(err)
			}
			check := func() error {
				if reason != ErrStorage && stop.Load() {
					return reason
				}
				return probe()
			}
			book := []byte("test")
			cmd := Command{Request: 1, Action: "send", Suffix: ".pdf", Removal: Removal{ID: SampleID, Size: 4, Digest: fmt.Sprintf("%x", sha256.Sum256(book))}}
			header, err := json.Marshal(cmd)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v2/sync" {
					t.Error("unexpected report", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				w.Header().Set("Content-Length", "4")
				w.Header().Set("X-Hylla-Command", string(header))
				w.Write(book[:2])
				w.(http.Flusher).Flush()
				// Make sure the reader is blocked during a partial download.
				for {
					files, err := filepath.Glob(filepath.Join(dir, ".*.part"))
					if err != nil {
						t.Error(err)
						return
					}
					if len(files) == 1 {
						break
					}
					select {
					case <-ctx.Done():
						return
					case <-time.After(5 * time.Millisecond):
					}
				}
				if reason == ErrStorage {
					if err := os.Rename(dir, dir+".old"); err != nil {
						t.Error(err)
						return
					}
					if err := os.Mkdir(dir, 0700); err != nil {
						t.Error(err)
						return
					}
					if err := os.WriteFile(filepath.Join(dir, ".hylla"), []byte("Hylla USB v1"), 0600); err != nil {
						t.Error(err)
						return
					}
				} else {
					stop.Store(true)
				}
				<-ctx.Done()
			}))
			defer server.Close()
			defer cancel()
			pair := Pairing{Key: "test", Certificate: server.Certificate().Raw, Address: netip.MustParseAddrPort(server.Listener.Addr().String())}
			if _, err := pair.guardedSync(ctx, root, check); !errors.Is(err, reason) {
				t.Fatal(err)
			}
			for _, path := range []string{dir, dir + ".old"} {
				entries, err := os.ReadDir(path)
				if os.IsNotExist(err) && path != dir && reason != ErrStorage {
					continue
				}
				if err != nil || len(entries) != 1 || entries[0].Name() != ".hylla" {
					t.Fatal("unexpected file", entries, err)
				}
			}
		})
	}
}

func TestStopBeforeRemoval(t *testing.T) {
	root := t.TempDir()
	dir := markedFolder(t, root)
	data := []byte("book")
	path := filepath.Join(dir, sampleName)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p := Pairing{Key: "test"}
	o := offer{4, fmt.Sprintf("%x", sha256.Sum256(data)), SampleID, managed.KEPUBSuffix}
	cmd := Removal{SampleID, 4, o.digest, p.receipt(info, o)}
	books, err := openBooks(root)
	if err != nil {
		t.Fatal(err)
	}
	defer books.Close()
	s := session{p, func() error { return ErrUSB }}
	if _, err := s.remove(t.Context(), books, cmd, ""); !errors.Is(err, ErrUSB) {
		t.Fatal(err)
	}
	if saved, err := os.ReadFile(path); err != nil || string(saved) != "book" {
		t.Fatal("removed during USB access", err)
	}
}

func TestSleepBeforePublication(t *testing.T) {
	root := t.TempDir()
	path := markedFolder(t, root)
	dir, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	o := offer{4, fmt.Sprintf("%x", sha256.Sum256([]byte("book"))), SampleID, managed.KEPUBSuffix}
	body := strings.NewReader("book")
	s := session{check: func() error {
		if body.Len() == 0 {
			return ErrSleep
		}
		return nil
	}}
	if _, err := s.download(t.Context(), dir, o, body); !errors.Is(err, ErrSleep) {
		t.Fatal(err)
	}
	if _, err := dir.Lstat(sampleName); !os.IsNotExist(err) {
		t.Fatal("file published after sleep", err)
	}
}

func TestInterruptedCopyPreservesReplacement(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	o := offer{size: 4}
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	src := replaceOnRead(func() {
		if err := dir.Rename(sampleName, ".old"); err != nil {
			t.Fatal(err)
		}
		if err := dir.WriteFile(sampleName, []byte("USB"), 0600); err != nil {
			t.Fatal(err)
		}
		cancel(ErrUSB)
	})
	if err := o.write(ctx, dir, sampleName, src); !errors.Is(err, ErrUSB) {
		t.Fatal(err)
	}
	if b, err := dir.ReadFile(sampleName); err != nil || string(b) != "USB" {
		t.Fatal("lost replacement", err)
	}
}

type replaceOnRead func()

func (replace replaceOnRead) Read(b []byte) (int, error) {
	replace()
	return copy(b, "book"), nil
}
