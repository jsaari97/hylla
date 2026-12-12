package kobo

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jsaari97/hylla/internal/kobo/managed"
	"github.com/jsaari97/hylla/internal/kobo/pairing"
)

type UninstallResult struct {
	Files      []string
	Backup     string
	PairingID  string
	FolderKept bool
}

// Uninstall removes only the recognized Hylla component on one USB reader.
// A preview runs the same ownership checks without writing to either device.
func Uninstall(ctx context.Context, preview bool) (UninstallResult, error) {
	var result UninstallResult
	d, err := find(ctx)
	if err != nil {
		return result, err
	}
	if d == nil {
		return result, errors.New("connect one Kobo with USB")
	}
	defer d.root.Close()
	base, err := os.UserConfigDir()
	if err != nil {
		return result, err
	}
	store, err := pairing.Local()
	if err != nil {
		return result, err
	}
	return d.uninstall(ctx, store, filepath.Join(base, "Hylla", "Kobo backups"), preview)
}

func (d *device) uninstall(ctx context.Context, store pairing.Store, backup string, preview bool) (result UninstallResult, err error) {
	status, err := d.checkSetup(ctx)
	if err != nil {
		return result, err
	}
	if status.PendingUpdate || status.MenuUninstall {
		return result, errors.New("finish the pending Kobo update or NickelMenu removal first")
	}
	if !status.HelperPathOccupied && !status.MenuPathOccupied {
		return result, nil
	}
	if !status.HelperPathOccupied || !status.MenuPathOccupied {
		return result, errors.New("incomplete Hylla installation. No files removed")
	}
	adds, err := managed.Directory(d.root, ".adds")
	if err != nil {
		return result, err
	}
	defer adds.Close()
	menu, err := managed.Directory(adds, "nm")
	if err != nil {
		return result, err
	}
	defer menu.Close()
	app, err := managed.Directory(adds, "hylla")
	if err != nil {
		return result, err
	}
	defer app.Close()
	menuData, program, err := installedFiles(menu, app)
	if err != nil {
		return result, err
	}
	config, err := readRegular(app, "pairing.json", 16<<10)
	if err != nil {
		return result, err
	}
	p, err := parsePairing(config)
	if err != nil {
		return result, err
	}
	result.PairingID, err = store.MatchingID(p)
	if err != nil {
		return result, err
	}

	var changes []replacement
	for _, file := range []replacement{
		{menu, "hylla", menuData, nil, 0600},
		{app, "reader", program, nil, 0700},
		{app, "pairing.json", config, nil, 0600},
	} {
		// FAT volumes can contain AppleDouble metadata for each installed file.
		// Keep unrelated dot files and anything with an unknown header.
		sidecar := "._" + file.name
		metadata, err := readRegular(file.dir, sidecar, 1<<20)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return result, err
		}
		if bytes.HasPrefix(metadata, []byte("\x00\x05\x16\x07\x00\x02\x00\x00Mac OS X        ")) {
			changes = append(changes, replacement{file.dir, sidecar, metadata, nil, 0600})
		}
		changes = append(changes, file)
	}
	for _, file := range changes {
		result.Files = append(result.Files, filepath.Join(file.dir.Name(), file.name))
	}
	if preview {
		return result, ctx.Err()
	}
	result.Backup, err = d.backupMenu(ctx, backup)
	if err != nil {
		return result, err
	}
	status, err = d.checkSetup(ctx)
	if err != nil {
		return result, err
	}
	if status.PendingUpdate || status.MenuUninstall {
		return result, errors.New("reader update or removal pending")
	}
	if !sameDirectory(d.root, ".adds", adds) || !sameDirectory(adds, "nm", menu) || !sameDirectory(adds, "hylla", app) {
		return result, errors.New("USB folders changed during setup")
	}
	err = commitChanges(ctx, changes, func() error {
		if result.PairingID == "" {
			return nil
		}
		id, err := store.MatchingID(p)
		if err != nil {
			return err
		}
		if id != result.PairingID {
			return errors.New("desktop pairing changed during uninstall")
		}
		return store.Revoke(id)
	})
	if err != nil {
		return result, err
	}
	// Never remove a nonempty directory or a replacement at this path.
	entries, err := fs.ReadDir(app.FS(), ".")
	if err != nil {
		return result, err
	}
	if len(entries) > 0 {
		result.FolderKept = true
		return result, nil
	}
	if !sameDirectory(adds, "hylla", app) {
		return result, errors.New("Hylla folder changed during cleanup")
	}
	return result, adds.Remove("hylla")
}

func sameDirectory(parent *os.Root, name string, dir *os.Root) bool {
	current, err := parent.Lstat(name)
	if err != nil || !current.IsDir() {
		return false
	}
	opened, err := dir.Stat(".")
	return err == nil && os.SameFile(opened, current)
}
