package kobo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/jsaari97/hylla/internal/kobo/managed"
	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

// Update preserves the existing pairing unless a new address is supplied.
// An empty program path requests pairing restoration alone.
func Update(ctx context.Context, path, digest string, address netip.AddrPort) (Installation, error) {
	var result Installation
	var data []byte
	var err error
	if path != "" {
		data, err = readerBuild(path, digest)
		if err != nil {
			return result, err
		}
	} else if !address.IsValid() {
		return result, errors.New("specify an update or a pairing address")
	}
	if address.IsValid() {
		if err := checkAddress(address); err != nil {
			return result, err
		}
	}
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
	return d.update(ctx, data, address, store, filepath.Join(base, "Hylla", "Kobo backups"))
}

func (d *device) allowUpdate(ctx context.Context) error {
	status, err := d.checkSetup(ctx)
	if err != nil {
		return err
	}
	if problems := status.commonBlockers(); len(problems) > 0 {
		return errors.New(strings.Join(problems, " "))
	}
	if !status.BookFolder {
		return errors.New("the marked Hylla book folder is missing")
	}
	if !status.HelperPathOccupied || !status.MenuPathOccupied {
		return errors.New("Hylla is not installed. Check the program and menu files")
	}
	return nil
}

func (d *device) update(ctx context.Context, data []byte, address netip.AddrPort, store pairing.Store, backup string) (result Installation, err error) {
	if err = d.allowUpdate(ctx); err != nil {
		return result, err
	}
	adds, err := managed.Directory(d.root, ".adds")
	if err != nil {
		return result, err
	}
	defer adds.Close()
	app, err := managed.Directory(adds, "hylla")
	if err != nil {
		return result, err
	}
	defer app.Close()
	menu, err := managed.Directory(adds, "nm")
	if err != nil {
		return result, err
	}
	defer menu.Close()
	oldMenu, oldReader, err := installedFiles(menu, app)
	if err != nil {
		return result, err
	}
	var changes []replacement
	if data != nil {
		changes = append(changes, replacement{app, "reader", oldReader, data, 0700}, replacement{menu, "hylla", oldMenu, []byte(menuText), 0600})
	}
	result.Backup, err = d.backupMenu(ctx, backup)
	if err != nil {
		return result, err
	}
	if address.IsValid() {
		change, id, err := restorePairing(app, store, address)
		if err != nil {
			return result, err
		}
		changes = append(changes, change)
		result.PairingID = id
	}
	if err = d.allowUpdate(ctx); err == nil {
		err = applyChanges(ctx, changes)
	}
	if err != nil && result.PairingID != "" {
		err = errors.Join(err, store.Revoke(result.PairingID))
		result.PairingID = ""
	}
	return result, err
}

func installedFiles(menu, app *os.Root) ([]byte, []byte, error) {
	oldMenu, err := readRegular(menu, "hylla", 4096)
	if err != nil || (string(oldMenu) != legacyMenu && string(oldMenu) != foregroundMenu && string(oldMenu) != menuText) {
		return nil, nil, errors.New("the Hylla menu file is missing or modified. Keep the existing file")
	}
	oldReader, err := readRegular(app, "reader", 32<<20)
	if err != nil {
		return nil, nil, err
	}
	if err = checkBuild(oldReader); err != nil {
		return nil, nil, err
	}
	return oldMenu, oldReader, nil
}

func parsePairing(old []byte) (wifi.Pairing, error) {
	var p wifi.Pairing
	if json.Unmarshal(old, &p) != nil || !p.Address.IsValid() || p.Key == "" {
		return p, errors.New("unrecognized pairing file. Existing file preserved")
	}
	canonical, _ := json.Marshal(p)
	cert, err := x509.ParseCertificate(p.Certificate)
	if err != nil || cert.VerifyHostname(p.Address.Addr().String()) != nil || !bytes.Equal(old, canonical) {
		return p, errors.New("modified pairing file. Existing file preserved")
	}
	return p, nil
}

func restorePairing(app *os.Root, store pairing.Store, address netip.AddrPort) (replacement, string, error) {
	var change replacement
	old, err := readRegular(app, "pairing.json", 16<<10)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return change, "", err
	}
	if err == nil {
		p, err := parsePairing(old)
		if err != nil {
			return change, "", err
		}
		active, err := store.MatchingID(p)
		if err != nil {
			return change, "", err
		}
		if active != "" {
			return change, "", fmt.Errorf("pairing %s still exists on this Mac. Revoke it before restoration", active)
		}
	}
	id, p, err := store.Create(address)
	if err != nil {
		return change, "", err
	}
	config, err := json.Marshal(p)
	if err != nil {
		return change, "", errors.Join(err, store.Revoke(id))
	}
	return replacement{app, "pairing.json", old, config, 0600}, id, nil
}

type replacement struct {
	dir           *os.Root
	name          string
	before, after []byte
	mode          os.FileMode
}

// Keep the original in memory for rollback. Verify a temporary copy before
// renaming it and refuse to replace a file changed since inspection.
func (r replacement) swap(before, after []byte) error {
	tmp := ".hylla-" + rand.Text()
	if after != nil {
		if err := writeNew(r.dir, tmp, after, r.mode); err != nil {
			return err
		}
		defer r.dir.Remove(tmp)
	}
	if before == nil {
		return publish(r.dir, tmp, r.name)
	}
	current, err := readRegular(r.dir, r.name, int64(len(before)))
	if err != nil {
		return err
	}
	if !bytes.Equal(current, before) {
		return fmt.Errorf("%s changed during setup", r.name)
	}
	if after == nil {
		return r.dir.Remove(r.name)
	}
	return r.dir.Rename(tmp, r.name)
}

func applyChanges(ctx context.Context, changes []replacement) error {
	return commitChanges(ctx, changes, nil)
}

// If the desktop operation fails, restore the USB files in reverse order.
func commitChanges(ctx context.Context, changes []replacement, commit func() error) (err error) {
	for _, r := range changes {
		if err = ctx.Err(); err != nil {
			return err
		}
		if bytes.Equal(r.before, r.after) {
			continue
		}
		if err = r.swap(r.before, r.after); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, r.swap(r.after, r.before))
			}
		}()
		if r.after == nil {
			if _, statErr := r.dir.Lstat(r.name); !errors.Is(statErr, os.ErrNotExist) {
				return fmt.Errorf("cannot verify removal of %s", r.name)
			}
			continue
		}
		saved, readErr := readRegular(r.dir, r.name, int64(len(r.after)))
		if readErr != nil || !bytes.Equal(saved, r.after) {
			return errors.New("cannot verify the USB update")
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if commit != nil {
		return commit()
	}
	return nil
}
