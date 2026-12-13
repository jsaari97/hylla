// Command kobo-setup checks a USB reader and manages Wi-Fi setup.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/netip"
	"os"

	"github.com/jsaari97/hylla/internal/kobo"
	"github.com/jsaari97/hylla/internal/kobo/pairing"
)

func main() {
	log.SetFlags(0)
	stage := flag.String("stage-menu", "", "path to NickelMenu v0.6.0 KoboRoot.tgz")
	approve := flag.Bool("approve-menu", false, "confirm NickelMenu is absent and approve the third-party modification and private configuration backup")
	backup := flag.Bool("backup-menu", false, "save a private copy of the NickelMenu files on this Mac")
	install := flag.String("install", "", "path to the trusted Linux ARMv7 Hylla reader build")
	update := flag.String("update", "", "replace the installed reader with a trusted ARMv7 build")
	restore := flag.Bool("restore", false, "create a new USB pairing after revocation")
	digest := flag.String("sha256", "", "expected reader SHA-256")
	address := flag.String("address", "", "Mac private IPv4 address and port")
	confirmed := flag.Bool("menu-confirmed", false, "confirm normal startup, NickelMenu and Kobo Store access")
	revoke := flag.String("revoke", "", "revoke a pairing ID without USB")
	uninstall := flag.Bool("uninstall", false, "remove the Hylla component and revoke its matching Mac pairing")
	preview := flag.Bool("dry-run", false, "preview -uninstall without changing files")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	fmt.Println("NickelMenu is a third-party modification to the Kobo interface.")
	ctx := context.Background()
	if *stage != "" || *approve {
		fmt.Println("After ejection the Kobo will install NickelMenu and restart. Setup saves a private Kobo configuration backup on this Mac.")
		if flag.NFlag() != 2 || !*approve || *stage == "" {
			log.Fatal("check that NickelMenu is absent, then use -stage-menu with -approve-menu alone")
		}
		backupPath, err := kobo.StageMenu(ctx, *stage)
		if backupPath != "" {
			fmt.Println("Verified private configuration backup at", backupPath)
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("NickelMenu package verified. Eject the Kobo and disconnect USB. Wait for the restart.")
		fmt.Println("Check normal startup, NickelMenu and Kobo Store access before reconnecting for -install. Hylla is not paired.")
		return
	}
	if *preview && !*uninstall {
		log.Fatal("use -dry-run with -uninstall")
	}
	if *uninstall {
		if flag.NFlag() != 1 && !(flag.NFlag() == 2 && *preview) {
			log.Fatal("use -uninstall alone or with -dry-run")
		}
		result, err := kobo.Uninstall(ctx, *preview)
		if result.Backup != "" {
			fmt.Println("Verified menu backup at", result.Backup)
		}
		if err != nil {
			log.Fatal(err)
		}
		if len(result.Files) == 0 {
			fmt.Println("No Hylla component found.")
			return
		}
		if *preview {
			fmt.Println("Preview only. Files for removal")
			for _, file := range result.Files {
				fmt.Println(file)
			}
			if result.PairingID != "" {
				fmt.Println("Pairing for revocation", result.PairingID)
			} else {
				fmt.Println("No matching Mac pairing found.")
			}
			return
		}
		fmt.Println("Removed the Hylla component. Books and NickelMenu remain in place.")
		if result.PairingID != "" {
			fmt.Println("Revoked the matching Mac pairing.")
		} else {
			fmt.Println("No matching Mac pairing found.")
		}
		if result.FolderKept {
			fmt.Println("Kept the Hylla program folder because it contains other files.")
		}
		return
	}
	if *revoke != "" {
		if flag.NFlag() != 1 {
			log.Fatal("use -revoke alone")
		}
		store, err := pairing.Local()
		if err != nil {
			log.Fatal(err)
		}
		if err := store.Revoke(*revoke); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Pairing revoked.")
		return
	}
	if *update != "" || *restore {
		if *install != "" || *backup || *confirmed || (*update != "") != (*digest != "") || *restore != (*address != "") {
			log.Fatal("use -update with -sha256, -restore with -address, or both pairs of options")
		}
		var addr netip.AddrPort
		if *restore {
			var err error
			addr, err = netip.ParseAddrPort(*address)
			if err != nil {
				log.Fatal("specify the Mac IPv4 address and port")
			}
		}
		result, err := kobo.Update(ctx, *update, *digest, addr)
		if result.Backup != "" {
			fmt.Println("Verified menu backup at", result.Backup)
		}
		if err != nil {
			log.Fatal(err)
		}
		if *update != "" {
			fmt.Println("Reader update verified.")
		}
		if *restore {
			fmt.Println("New pairing ID", result.PairingID)
		}
		return
	}
	if *install != "" {
		if !*confirmed || *backup || *digest == "" {
			log.Fatal("installation requires -menu-confirmed, -sha256 and -address")
		}
		addr, err := netip.ParseAddrPort(*address)
		if err != nil {
			log.Fatal("specify the Mac IPv4 address and port")
		}
		result, err := kobo.Install(ctx, *install, *digest, addr)
		if result.Backup != "" {
			fmt.Println("Verified menu backup at", result.Backup)
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Installed. Pairing ID", result.PairingID)
		return
	}
	if flag.NFlag() > 0 && (!*backup || flag.NFlag() != 1) {
		log.Fatal("invalid setup options")
	}
	fmt.Println("This command does not change the reader.")
	if *backup {
		path, err := kobo.BackupMenu(ctx)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Verified menu backup at", path)
		return
	}
	s, err := kobo.CheckSetup(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if s.Firmware == "" {
		s.Firmware = "Unknown"
	}
	fmt.Printf("%s, firmware %s\n", s.Model, s.Firmware)
	fmt.Printf("Pending Kobo update files found: %t\n", s.PendingUpdate)
	fmt.Printf("NickelMenu folder found: %t\n", s.MenuDirectory)
	fmt.Printf("NickelMenu document matches the tested copy: %t\n", s.MenuDocMatches)
	fmt.Printf("Verified Hylla book folder found: %t\n", s.BookFolder)
	if problems := s.Blockers(); len(problems) > 0 {
		for _, problem := range problems {
			fmt.Println(problem)
		}
		os.Exit(1)
	}
	fmt.Println("USB checks passed. Confirm normal startup, NickelMenu and Kobo Store access before installation.")
}
