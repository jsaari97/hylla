package kobo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

const id = "792ac999-2e6a-4daa-a49b-1e07b2af3759"

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) *device {
	t.Helper()
	path := t.TempDir()
	if d, err := openDevice(path); d != nil || err != nil {
		t.Fatal("unexpected reader", err)
	}
	meta := filepath.Join(path, ".kobo")
	if err := os.Mkdir(meta, 0755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(meta, "KoboReader.sqlite"), "unchanged")
	write(t, filepath.Join(meta, "version"), "test-serial,firmware")
	d, err := openDevice(path)
	if err != nil || d == nil {
		t.Fatal("reader not found", err)
	}
	t.Cleanup(func() { d.root.Close() })
	d.status.FreeBytes = 1 << 20
	return d
}

func TestTransfer(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS transfer")
	}
	for _, ext := range []string{".epub", ".pdf"} {
		t.Run(ext, func(t *testing.T) {
			d := fixture(t)
			ctx := t.Context()
			s, err := d.inspect(ctx)
			if err != nil || len(s.Files) != 0 || s.Key == "" || s.Name == "" {
				t.Fatal(s, err)
			}
			if _, err := d.root.Stat(folder); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("scan modified reader")
			}
			name := id + ext
			source := filepath.Join(t.TempDir(), name)
			original := "book data"
			deviceName := name
			if ext == ".epub" {
				original = sampleEPUB(t)
				deviceName = id + kepubSuffix
			}
			write(t, source, original)
			if err := d.transfer(ctx, "another reader", source, false); err == nil {
				t.Fatal("accepted wrong reader")
			}
			if err := d.transfer(ctx, s.Key, source, false); err != nil {
				t.Fatal(err)
			}
			if err := d.transfer(ctx, s.Key, source, false); err == nil {
				t.Fatal("accepted duplicate")
			}
			dest := filepath.Join(d.root.Name(), folder, deviceName)
			if ext == ".epub" {
				checkKEPUB(t, dest)
			} else if data, err := os.ReadFile(dest); err != nil || string(data) != original {
				t.Fatal("copy changed", err)
			}
			other := filepath.Join(filepath.Dir(dest), "other.pdf")
			write(t, other, "keep")
			s, err = d.inspect(ctx)
			if err != nil || !slices.Equal(s.Files, []string{name}) {
				t.Fatal(s, err)
			}
			if err := d.transfer(ctx, s.Key, source, true); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("copy remains")
			}
			for path, want := range map[string]string{source: original, other: "keep", filepath.Join(d.root.Name(), ".kobo", "KoboReader.sqlite"): "unchanged"} {
				if data, err := os.ReadFile(path); err != nil || string(data) != want {
					t.Fatal(path, err)
				}
			}
		})
	}
}

func TestRefuseUnmanagedFiles(t *testing.T) {
	for _, kind := range []string{"folder link", "unmarked folder", "file link", "bad name"} {
		t.Run(kind, func(t *testing.T) {
			d := fixture(t)
			path := filepath.Join(t.TempDir(), id+".pdf")
			write(t, path, "keep")
			dest := filepath.Join(d.root.Name(), folder)
			switch kind {
			case "folder link":
				if err := os.Symlink(filepath.Dir(path), dest); err != nil {
					t.Fatal(err)
				}
			case "unmarked folder":
				if err := os.Mkdir(dest, 0755); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(dest, filepath.Base(path)), "keep")
			case "file link":
				dir, err := d.booksDir(true)
				if err != nil {
					t.Fatal(err)
				}
				dir.Close()
				if err := os.Symlink(path, filepath.Join(dest, filepath.Base(path))); err != nil {
					t.Fatal(err)
				}
			case "bad name":
				path = filepath.Join(filepath.Dir(path), "other.pdf")
			}
			for _, remove := range []bool{false, true} {
				if err := d.transfer(t.Context(), d.status.Key, path, remove); err == nil {
					t.Fatal("accepted unsafe operation")
				}
			}
		})
	}
}

func TestTransferFailure(t *testing.T) {
	d := fixture(t)
	path := filepath.Join(t.TempDir(), id+".pdf")
	write(t, path, "contents")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := d.transfer(ctx, d.status.Key, path, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	d.status.FreeBytes = 1
	if err := d.transfer(t.Context(), d.status.Key, path, false); err == nil {
		t.Fatal("ignored free space")
	}
	s, err := d.inspect(t.Context())
	if err != nil || len(s.Files) != 0 {
		t.Fatal(s, err)
	}
}

func TestEject(t *testing.T) {
	for _, tc := range []string{"success", "changed", "cancelled", "busy"} {
		t.Run(tc, func(t *testing.T) {
			d := fixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			key := d.status.Key
			if tc == "changed" {
				key = "other"
			}
			if tc == "cancelled" {
				cancel()
			}
			called := false
			err := d.eject(ctx, key, func(_ context.Context, path string) error {
				called = true
				if path != d.root.Name() {
					t.Fatal("wrong mount", path)
				}
				if _, err := d.root.Stat("."); !errors.Is(err, os.ErrClosed) {
					t.Fatal("mount still open", err)
				}
				if tc == "busy" {
					return errors.New("busy")
				}
				return nil
			})
			if called != (tc == "success" || tc == "busy") || (err == nil) != (tc == "success") {
				t.Fatalf("called=%v err=%v", called, err)
			}
		})
	}
}

func TestModelName(t *testing.T) {
	const prefix = "serial,version,firmware,field,field,00000000-0000-0000-0000-000000000"
	for input, want := range map[string]string{
		prefix + "384\r\n":   "Kobo Libra H2O",
		prefix + "390,extra": "Kobo Libra Colour",
		prefix + "999":       "KOBOeReader",
		"serial,384":         "KOBOeReader",
		"a,b,c,d,e,384":      "KOBOeReader",
	} {
		if got := modelName([]byte(input), "KOBOeReader"); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}
