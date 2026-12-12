package kobo

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestReaderMatchesUSB(t *testing.T) {
	d := fixture(t)
	dir, err := d.booksDir(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	const legacy = "192ac999-2e6a-4daa-a49b-1e07b2af3759"
	const pdf = "292ac999-2e6a-4daa-a49b-1e07b2af3759"
	for _, name := range []string{id + kepubSuffix, legacy + ".epub", pdf + ".pdf", id + ".epub.part", "other.pdf", "bad.kepub.epub", strings.ToUpper(id) + ".pdf"} {
		write(t, filepath.Join(dir.Name(), name), "test")
	}
	if err := dir.Mkdir("392ac999-2e6a-4daa-a49b-1e07b2af3759.pdf", 0755); err != nil {
		t.Fatal(err)
	}
	if err := dir.Symlink(pdf+".pdf", "492ac999-2e6a-4daa-a49b-1e07b2af3759.pdf"); err != nil {
		t.Fatal(err)
	}
	usb, err := d.inspect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, name := range usb.Files {
		want = append(want, strings.TrimSuffix(name, filepath.Ext(name)))
	}
	if !slices.Equal(want, []string{legacy, pdf, id}) {
		t.Fatal(want)
	}
	for _, duplicate := range []bool{false, true} {
		if duplicate {
			write(t, filepath.Join(dir.Name(), id+".epub"), "legacy")
		}
		got, err := wifi.Scan(t.Context(), d.root.Name())
		if err != nil || !slices.Equal(got.IDs, want) {
			t.Fatal(got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if inv, err := wifi.Scan(ctx, d.root.Name()); err == nil || inv.IDs != nil {
		t.Fatal(inv, err)
	}
}

func TestReaderRejectsInvalidFolder(t *testing.T) {
	for _, kind := range []string{"missing", "folder link", "marker link", "missing marker", "wrong marker"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, folder)
			marker := filepath.Join(dir, ".hylla")
			if kind == "folder link" {
				target := t.TempDir()
				write(t, filepath.Join(target, ".hylla"), "Hylla USB v1")
				if err := os.Symlink(target, dir); err != nil {
					t.Fatal(err)
				}
			} else if kind != "missing" {
				if err := os.Mkdir(dir, 0755); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "marker link":
					write(t, filepath.Join(dir, "target"), "Hylla USB v1")
					if err := os.Symlink("target", marker); err != nil {
						t.Fatal(err)
					}
				case "wrong marker":
					write(t, marker, "Hylla USB v2")
				}
			}
			if inv, err := wifi.Scan(t.Context(), root); err == nil || inv.IDs != nil {
				t.Fatal(inv, err)
			}
		})
	}
}
