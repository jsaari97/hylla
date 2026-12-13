package kobo

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func menuFixture(t *testing.T) *device {
	t.Helper()
	d := setupFixture(t)
	if err := d.root.Mkdir(".kobo/Kobo", 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d.root.Name(), ".kobo", "Kobo", koboConfig), "private")
	return d
}

func TestMenuDigest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "KoboRoot.tgz")
	write(t, path, "bad")
	if _, err := menuPackage(path); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatal(err)
	}
}

func TestStageMenu(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS USB publication")
	}
	data := []byte("verified package")
	if path := os.Getenv("HYLLA_TEST_NICKELMENU"); path != "" {
		var err error
		data, err = menuPackage(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	d := menuFixture(t)
	parent := t.TempDir()
	backup, err := d.stageMenu(t.Context(), data, parent)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(backup, koboConfig)
	if saved, err := os.ReadFile(path); err != nil || string(saved) != "private" {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe backup", err)
	}
	if _, err := d.root.Lstat(".adds"); !os.IsNotExist(err) {
		t.Fatal("unexpected installation", err)
	}
	if dir, err := d.stageMenu(t.Context(), []byte("replacement"), parent); err == nil || dir != "" {
		t.Fatal("repeat succeeded", err)
	}
	if saved, err := d.root.ReadFile(".kobo/KoboRoot.tgz"); err != nil || !bytes.Equal(saved, data) {
		t.Fatal("wrong package", err)
	}
}

func TestStageMenuRefusal(t *testing.T) {
	for _, name := range []string{".adds/nm/doc", ".adds/nm/uninstall", ".adds/hylla/reader", ".kobo/upgrade", ".kobo/manifest.md5sum", ".kobo/KOBOROOT.TGZ", ".kobo/version", ".kobo/Kobo/" + koboConfig} {
		t.Run(name, func(t *testing.T) {
			d := menuFixture(t)
			path := filepath.Join(d.root.Name(), name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			value := "keep"
			if filepath.Base(name) == koboConfig {
				value = ""
			}
			write(t, path, value)
			if backup, err := d.stageMenu(t.Context(), []byte("new"), t.TempDir()); err == nil || backup != "" {
				t.Fatal(backup, err)
			}
			if saved, err := os.ReadFile(path); err != nil || string(saved) != value {
				t.Fatal("changed file", err)
			}
			if !strings.EqualFold(name, ".kobo/KoboRoot.tgz") {
				if _, err := d.root.Lstat(".kobo/KoboRoot.tgz"); !os.IsNotExist(err) {
					t.Fatal("unexpected package", err)
				}
			}
		})
	}
}

func TestInterruptedMenuStage(t *testing.T) {
	for _, reason := range []string{"partial", "cancel", "update", "menu"} {
		t.Run(reason, func(t *testing.T) {
			d := menuFixture(t)
			meta, err := d.root.OpenRoot(".kobo")
			if err != nil {
				t.Fatal(err)
			}
			defer meta.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			data := "complete"
			switch reason {
			case "partial":
				data = "com"
			case "cancel":
				cancel()
			case "update":
				write(t, filepath.Join(meta.Name(), "KoboRoot.tgz"), "keep")
			case "menu":
				makeMenu(t, d)
			}
			write(t, filepath.Join(meta.Name(), ".test.part"), data)
			if err := d.finishMenu(ctx, meta, ".test.part", []byte("complete")); err == nil {
				t.Fatal("published package")
			}
			if _, err := meta.Lstat(".test.part"); !os.IsNotExist(err) {
				t.Fatal("temporary file remains")
			}
			saved, err := meta.ReadFile("KoboRoot.tgz")
			if reason == "update" {
				if err != nil || string(saved) != "keep" {
					t.Fatal("update changed", err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("unexpected package", err)
			}
		})
	}
}
