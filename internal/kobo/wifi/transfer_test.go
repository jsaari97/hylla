package wifi

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
)

func TestStaging(t *testing.T) {
	o := offer{id: SampleID, suffix: ".kepub.epub", size: 4, digest: fmt.Sprintf("%x", sha256.Sum256([]byte("book")))}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	for _, body := range []string{"boo", "books", "bad!"} {
		if err := o.write(t.Context(), dir, ".test.part", strings.NewReader(body)); err == nil {
			t.Fatal("accepted", body)
		}
		if _, err := dir.Stat(".test.part"); !os.IsNotExist(err) {
			t.Fatal("temporary file remains")
		}
	}
	if err := dir.Symlink("missing", sampleName); err != nil {
		t.Fatal(err)
	}
	if _, err := o.existing(t.Context(), dir); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestLowStorage(t *testing.T) {
	ctx := t.Context()
	mount := t.TempDir()
	markedFolder(t, mount)
	dir, err := openBooks(mount)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	const original = "00000000-0000-4000-8000-000000000001.epub"
	if err := dir.WriteFile(original, []byte("USB copy"), 0600); err != nil {
		t.Fatal(err)
	}

	o := offer{id: SampleID, suffix: ".pdf", size: 4, digest: fmt.Sprintf("%x", sha256.Sum256([]byte("book")))}
	// Reserve two file copies plus 1 MiB for the FAT fallback.
	required := uint64(2*o.size) + (1 << 20)
	if err := o.checkSpace(required - 1); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal("accepted too little space", err)
	}
	if err := o.checkSpace(required); err != nil {
		t.Fatal(err)
	}

	// Free space can change after the initial check.
	s := session{check: ctx.Err}
	partial := io.MultiReader(strings.NewReader("bo"), iotest.ErrReader(syscall.ENOSPC))
	if _, err := s.download(ctx, dir, o, partial); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal("lost storage error", err)
	}
	entries, err := os.ReadDir(dir.Name())
	if err != nil || len(entries) != 2 {
		t.Fatal("partial download remains", entries, err)
	}
	if got, err := dir.ReadFile(original); err != nil || string(got) != "USB copy" {
		t.Fatal("USB copy changed", err)
	}
	if result, err := s.download(ctx, dir, o, strings.NewReader("book")); err != nil || result != Verified {
		t.Fatal("retry failed", result, err)
	}
}
