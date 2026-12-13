package kobo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/jsaari97/hylla/internal/kobo/managed"
	"github.com/jsaari97/hylla/internal/kobo/pairing"
)

const legacyMenu = `menu_item :main :Sync with Hylla :cmd_output :9000:/mnt/onboard/.adds/hylla/reader -pairing /mnt/onboard/.adds/hylla/pairing.json
menu_item :main :Refresh books :nickel_misc :rescan_books_full
`

// NickelMenu hides output on nonzero exit. Display the reader's error
// message while retaining the failing exit status outside NickelMenu.
const foregroundMenu = `menu_item :main :Sync with Hylla :cmd_output :9000:/mnt/onboard/.adds/hylla/reader -pairing /mnt/onboard/.adds/hylla/pairing.json 2>&1 || true
menu_item :main :Refresh books :nickel_misc :rescan_books_full
`

// cmd_output cannot wait for a long transfer. Only the status query
// runs in the foreground. The worker exits after one request.
const menuText = `menu_item :main :Sync with Hylla :cmd_spawn :quiet:exec /mnt/onboard/.adds/hylla/reader -background -pairing /mnt/onboard/.adds/hylla/pairing.json
    chain_success :dbg_toast :Check Hylla sync status before you refresh books or connect USB.
menu_item :main :Hylla sync status :cmd_output :9000:/mnt/onboard/.adds/hylla/reader -status -pairing /mnt/onboard/.adds/hylla/pairing.json 2>&1 || true
menu_item :main :Refresh books :nickel_misc :rescan_books_full
`

type Installation struct {
	PairingID string
	Backup    string
}

func readerBuild(path, digest string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return nil, errors.New("invalid reader program")
	}
	data, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() || fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, errors.New("reader SHA-256 mismatch")
	}
	return data, checkBuild(data)
}

func checkBuild(data []byte) error {
	build, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil || build.Path != "github.com/jsaari97/hylla/cmd/hylla-reader" {
		return errors.New("expected a Hylla reader build")
	}
	settings := map[string]string{}
	for _, s := range build.Settings {
		settings[s.Key] = s.Value
	}
	if settings["GOOS"] != "linux" || settings["GOARCH"] != "arm" || settings["GOARM"] != "7" || settings["CGO_ENABLED"] != "0" {
		return errors.New("expected the static Linux ARMv7 build")
	}
	return nil
}

// Install requires prior confirmation that NickelMenu runs on this reader.
func Install(ctx context.Context, path, digest string, address netip.AddrPort) (Installation, error) {
	var result Installation
	data, err := readerBuild(path, digest)
	if err != nil {
		return result, err
	}
	if err := checkAddress(address); err != nil {
		return result, err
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
	return d.install(ctx, data, address, store, filepath.Join(base, "Hylla", "Kobo backups"))
}

func (d *device) install(ctx context.Context, data []byte, address netip.AddrPort, store pairing.Store, backupDir string) (Installation, error) {
	var result Installation
	if err := d.allowInstall(ctx); err != nil {
		return result, err
	}
	backup, err := d.backupMenu(ctx, backupDir)
	if err != nil {
		return result, err
	}
	result.Backup = backup
	id, p, err := store.Create(address)
	if err != nil {
		return result, err
	}
	config, err := json.Marshal(p)
	if err == nil {
		err = d.allowInstall(ctx)
	}
	if err == nil {
		err = d.installFiles(ctx, data, config)
	}
	if err != nil {
		return result, errors.Join(err, store.Revoke(id))
	}
	result.PairingID = id
	return result, nil
}

func (d *device) allowInstall(ctx context.Context) error {
	status, err := d.checkSetup(ctx)
	if err != nil {
		return err
	}
	if problems := status.Blockers(); len(problems) > 0 {
		return errors.New(strings.Join(problems, " "))
	}
	return nil
}

// Create only new files. Publish the separate menu entry last.
func (d *device) installFiles(ctx context.Context, data, config []byte) (err error) {
	adds, err := managed.Directory(d.root, ".adds")
	if err != nil {
		return err
	}
	defer adds.Close()
	menu, err := managed.Directory(adds, "nm")
	if err != nil {
		return err
	}
	defer menu.Close()
	if err := adds.Mkdir("hylla", 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, adds.Remove("hylla"))
		}
	}()
	app, err := managed.Directory(adds, "hylla")
	if err != nil {
		return err
	}
	defer app.Close()
	if err = writeNew(app, "reader", data, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, app.Remove("reader"))
		}
	}()
	if err = writeNew(app, "pairing.json", config, 0600); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, app.Remove("pairing.json"))
		}
	}()
	tmp := ".hylla-" + rand.Text()
	if err = writeNew(menu, tmp, []byte(menuText), 0600); err != nil {
		return err
	}
	defer menu.Remove(tmp)
	if err = ctx.Err(); err != nil {
		return err
	}
	books, err := d.booksDir(true)
	if err != nil {
		return err
	}
	books.Close()
	return publish(menu, tmp, "hylla")
}

func writeNew(dir *os.Root, name string, data []byte, mode os.FileMode) (err error) {
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, dir.Remove(name))
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	saved, err := dir.ReadFile(name)
	if err != nil {
		return err
	}
	if !bytes.Equal(saved, data) {
		return errors.New("file verification failed")
	}
	return nil
}

func checkAddress(address netip.AddrPort) error {
	if !address.Addr().Is4() || !address.Addr().IsPrivate() || address.Port() == 0 {
		return errors.New("specify the Mac private IPv4 address and port")
	}
	listener, err := net.Listen("tcp4", address.String())
	if err != nil {
		return err
	}
	return listener.Close()
}
