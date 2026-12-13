package kobo

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

// SetupStatus contains no serial number, menu contents or pairing data.
type SetupStatus struct {
	Model              string
	Firmware           string
	Tested             bool
	PendingUpdate      bool
	MenuDirectory      bool
	MenuDocMatches     bool
	MenuUninstall      bool
	HelperPathOccupied bool
	MenuPathOccupied   bool
	BookFolder         bool
}

// This is the document from the tested Libra H2O. It does not identify
// the installed binary or prove that NickelMenu starts.
const testedMenuDoc = "01f0ea473840b3985b5923f38195ec816c38bab2c5e00caa914c6a81f8d02fd1"

var firmwarePattern = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,8}$`)

func CheckSetup(ctx context.Context) (SetupStatus, error) {
	d, err := find(ctx)
	if err != nil {
		return SetupStatus{}, err
	}
	if d == nil {
		return SetupStatus{}, errors.New("connect one Kobo with USB")
	}
	defer d.root.Close()
	return d.checkSetup(ctx)
}

func (d *device) checkSetup(ctx context.Context) (SetupStatus, error) {
	var status SetupStatus
	if err := ctx.Err(); err != nil {
		return status, err
	}
	meta, err := managed.Directory(d.root, ".kobo")
	if err != nil {
		return status, err
	}
	defer meta.Close()
	version, err := readVersion(meta)
	if err != nil {
		return status, err
	}
	if err := d.checkKey(deviceKey(version)); err != nil {
		return status, err
	}
	status.Model = modelName(version, "Unknown")
	fields := strings.Split(string(version), ",")
	if len(fields) >= 3 {
		firmware := strings.TrimSpace(fields[2])
		if firmwarePattern.MatchString(firmware) {
			status.Firmware = firmware
		}
	}
	status.Tested = status.Model == "Kobo Libra H2O" && status.Firmware == "4.38.23852"
	entries, err := fs.ReadDir(meta.FS(), ".")
	if err != nil {
		return status, err
	}
	for _, entry := range entries {
		switch strings.ToLower(entry.Name()) {
		case "koboroot.tgz", "upgrade", "manifest.md5sum":
			status.PendingUpdate = true
		}
	}
	books, err := d.booksDir(false)
	if err == nil {
		books.Close()
		status.BookFolder = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return status, err
	}
	adds, err := managed.Directory(d.root, ".adds")
	if errors.Is(err, fs.ErrNotExist) {
		return status, ctx.Err()
	}
	if err != nil {
		return status, err
	}
	defer adds.Close()
	status.HelperPathOccupied, err = occupied(adds, "hylla")
	if err != nil {
		return status, err
	}
	menu, err := managed.Directory(adds, "nm")
	if errors.Is(err, fs.ErrNotExist) {
		return status, ctx.Err()
	}
	if err != nil {
		return status, err
	}
	defer menu.Close()
	status.MenuDirectory = true
	status.MenuUninstall, err = occupied(menu, "uninstall")
	if err != nil {
		return status, err
	}
	status.MenuPathOccupied, err = occupied(menu, "hylla")
	if err != nil {
		return status, err
	}
	data, err := readRegular(menu, "doc", 1<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return status, ctx.Err()
	}
	if err != nil {
		return status, err
	}
	status.MenuDocMatches = fmt.Sprintf("%x", sha256.Sum256(data)) == testedMenuDoc
	return status, ctx.Err()
}

// An existing path is never proof of ownership, even if it is a link.
func occupied(root *os.Root, name string) (bool, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Blockers lists reasons to stop before a first installation.
func (s SetupStatus) Blockers() []string {
	problems := s.commonBlockers()
	if s.HelperPathOccupied || s.MenuPathOccupied {
		problems = append(problems, "A Hylla installation path is in use. Use -update or -restore for an existing installation.")
	}
	return problems
}

func (s SetupStatus) readerBlockers() []string {
	var problems []string
	if !s.Tested {
		problems = append(problems, "This model and firmware combination has not passed the hardware tests.")
	}
	if s.PendingUpdate {
		problems = append(problems, "A Kobo update may be pending.")
	}
	if s.MenuUninstall {
		problems = append(problems, "NickelMenu removal is pending.")
	}
	return problems
}

func (s SetupStatus) commonBlockers() []string {
	problems := s.readerBlockers()
	if !s.MenuDirectory {
		problems = append(problems, "No NickelMenu folder found. Check the reader before using -stage-menu.")
	} else if !s.MenuDocMatches {
		problems = append(problems, "Unknown or incomplete NickelMenu installation. Check the missing or different document.")
	}
	return problems
}
