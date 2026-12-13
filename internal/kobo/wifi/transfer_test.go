package wifi

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestStaging(t *testing.T) {
	o := offer{id: SampleID, suffix: ".kepub.epub", size: 4, digest: fmt.Sprintf("%x", sha256.Sum256([]byte("book")))}
	if o.checkSpace(3) == nil || o.checkSpace(2<<20) != nil {
		t.Fatal("invalid space check")
	}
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
