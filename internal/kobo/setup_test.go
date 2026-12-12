package kobo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const setupVersion = "private-serial,unused,4.38.23852,unused,unused,00000000-0000-0000-0000-000000000384"

func setupFixture(t *testing.T) *device {
	t.Helper()
	d := fixture(t)
	write(t, filepath.Join(d.root.Name(), ".kobo", "version"), setupVersion)
	d.status.Key = deviceKey([]byte(setupVersion))
	return d
}

func makeMenu(t *testing.T, d *device) string {
	t.Helper()
	path := filepath.Join(d.root.Name(), ".adds", "nm")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSetupInspection(t *testing.T) {
	d := setupFixture(t)
	s, err := d.checkSetup(t.Context())
	if err != nil || !s.Tested || s.Model != "Kobo Libra H2O" || s.Firmware != "4.38.23852" || s.MenuDirectory || s.BookFolder || len(s.Blockers()) != 1 {
		t.Fatal(s, err)
	}
	for _, name := range []string{"Hylla", ".adds"} {
		if _, err := d.root.Lstat(name); !os.IsNotExist(err) {
			t.Fatal("inspection created", name)
		}
	}
	menu := makeMenu(t, d)
	write(t, filepath.Join(menu, "doc"), "custom")
	write(t, filepath.Join(menu, "hylla-test"), "keep")
	dir, err := d.booksDir(true)
	if err != nil {
		t.Fatal(err)
	}
	dir.Close()
	s, err = d.checkSetup(t.Context())
	if err != nil || !s.MenuDirectory || s.MenuDocMatches || !s.BookFolder || s.MenuPathOccupied || s.HelperPathOccupied || len(s.Blockers()) != 1 {
		t.Fatal(s, err)
	}
	s.MenuDocMatches = true
	if len(s.Blockers()) != 0 {
		t.Fatal(s.Blockers())
	}
	write(t, filepath.Join(menu, "hylla"), "unrelated")
	write(t, filepath.Join(menu, "uninstall"), "")
	if err := d.root.Symlink("missing", ".adds/hylla"); err != nil {
		t.Fatal(err)
	}
	s, err = d.checkSetup(t.Context())
	if err != nil || !s.MenuPathOccupied || !s.HelperPathOccupied || !s.MenuUninstall || len(s.Blockers()) < 3 {
		t.Fatal(s, err)
	}
}

func TestSetupUpdates(t *testing.T) {
	for _, name := range []string{"KoboRoot.tgz", "KOBOROOT.TGZ", "upgrade", "manifest.md5sum"} {
		t.Run(name, func(t *testing.T) {
			d := setupFixture(t)
			path := filepath.Join(d.root.Name(), ".kobo", name)
			if name == "upgrade" {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, path, "update")
			}
			s, err := d.checkSetup(t.Context())
			if err != nil || !s.PendingUpdate || len(s.Blockers()) != 2 {
				t.Fatal(s, err)
			}
			if name != "upgrade" {
				if data, err := os.ReadFile(path); err != nil || string(data) != "update" {
					t.Fatal("update changed")
				}
			}
		})
	}
}

func TestSetupRejectsUnsafeReader(t *testing.T) {
	d := setupFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.checkSetup(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, version := range []string{strings.Replace(setupVersion, "384", "999", 1), strings.Replace(setupVersion, "4.38.23852", "4.39.0", 1), "serial,unused,private-data"} {
		write(t, filepath.Join(d.root.Name(), ".kobo", "version"), version)
		if _, err := d.checkSetup(t.Context()); err == nil {
			t.Fatal("accepted changed reader")
		}
		d.status.Key = deviceKey([]byte(version))
		s, err := d.checkSetup(t.Context())
		if err != nil || s.Tested || strings.Contains(s.Firmware, "private") {
			t.Fatal(s, err)
		}
	}
	if err := d.root.Symlink(".kobo", ".adds"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.checkSetup(t.Context()); err == nil {
		t.Fatal("accepted directory link")
	}
}

func TestMenuBackup(t *testing.T) {
	d := setupFixture(t)
	menu := makeMenu(t, d)
	parent := t.TempDir()
	write(t, filepath.Join(menu, "custom"), "first")
	write(t, filepath.Join(menu, ".hidden"), "hidden")
	write(t, filepath.Join(d.root.Name(), ".adds", "pairing.json"), "private")
	path, err := d.backupMenu(t.Context(), parent)
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(path)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	write(t, filepath.Join(menu, "custom"), "second")
	next, err := d.backupMenu(t.Context(), parent)
	if err != nil || next == path {
		t.Fatal(next, err)
	}
	for dir, want := range map[string]string{path: "first", next: "second"} {
		file := filepath.Join(dir, "custom")
		data, err := os.ReadFile(file)
		if err != nil || string(data) != want {
			t.Fatal(dir, err)
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("backup permissions", err)
		}
	}
	if err := os.Symlink("../pairing.json", filepath.Join(menu, "unsafe")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.backupMenu(t.Context(), parent); err == nil {
		t.Fatal("followed link")
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 2 {
		t.Fatal("incomplete backup remains", entries, err)
	}
}
