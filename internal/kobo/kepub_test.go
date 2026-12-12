package kobo

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sampleEPUB(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, entry := range []struct{ name, data string }{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"book.opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/><manifest><item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="chapter"/></spine></package>`},
		{"chapter.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Test</title></head><body><p>First sentence. Second sentence.</p></body></html>`},
	} {
		w, err := archive.CreateHeader(&zip.FileHeader{Name: entry.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(entry.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func checkKEPUB(t *testing.T, path string) {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := fs.ReadFile(r, "chapter.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`class="koboSpan"`, `id="kobo.1.1"`, "First sentence.", "Second sentence."} {
		if !bytes.Contains(data, []byte(part)) {
			t.Fatalf("missing %s in %s", part, data)
		}
	}
}

func TestLegacyEPUB(t *testing.T) {
	d := fixture(t)
	dir, err := d.booksDir(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	name := id + ".epub"
	write(t, filepath.Join(dir.Name(), name), "old copy")
	source := filepath.Join(t.TempDir(), name)
	write(t, source, sampleEPUB(t))
	s, err := d.inspect(t.Context())
	if err != nil || !slices.Equal(s.Files, []string{name}) {
		t.Fatal(s, err)
	}
	if err := d.transfer(t.Context(), s.Key, source, false); err == nil {
		t.Fatal("created duplicate")
	}
	if err := d.transfer(t.Context(), s.Key, source, true); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.Stat(name); !os.IsNotExist(err) {
		t.Fatal("legacy copy remains", err)
	}
}

func TestKEPUBFailure(t *testing.T) {
	for _, test := range []struct{ name, input, message string }{
		{"invalid", "invalid EPUB", "convert EPUB to KEPUB"},
		{"space", sampleEPUB(t), "not enough space"},
	} {
		t.Run(test.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			d := fixture(t)
			d.status.FreeBytes = 1
			source := filepath.Join(t.TempDir(), id+".epub")
			write(t, source, test.input)
			if err := d.transfer(t.Context(), d.status.Key, source, false); err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(filepath.Join(d.root.Name(), folder))
			if err != nil || len(entries) != 1 || entries[0].Name() != ".hylla" {
				t.Fatal("incomplete transfer", entries, err)
			}
			if files, err := filepath.Glob(filepath.Join(tmp, "hylla-*.kepub.epub")); err != nil || len(files) != 0 {
				t.Fatal("temporary file remains", files, err)
			}
		})
	}
}
