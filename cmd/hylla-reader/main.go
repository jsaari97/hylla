// Command hylla-reader runs one sync session and exits.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func main() {
	mount := flag.String("mount", "/mnt/onboard", "reader storage root")
	path := flag.String("pairing", "", "path to the test pairing file")
	receive := flag.Bool("receive-sample", false, "accept the phase 2.1 test book")
	syncSample := flag.Bool("sync-sample", false, "accept an explicit send or removal of the phase 2.1 test book")
	background := flag.Bool("background", false, "run one paired sync and store its status")
	status := flag.Bool("status", false, "show the last background sync status")
	flag.Parse()
	if (*background || *status) && (*receive || *syncSample || (*background && *status)) {
		flag.Usage()
		os.Exit(2)
	}
	if *background || *status {
		fmt.Println(menuSync(*path, *mount, *status))
		return
	}
	result, err := run(*path, *mount, *receive, *syncSample)
	if err != nil {
		fmt.Fprintln(os.Stderr, message(err))
		os.Exit(1)
	}
	fmt.Println(result)
}

func run(path, mount string, receive, syncSample bool) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", wifi.ErrPairing
	}
	return runPaired(data, mount, receive, syncSample)
}

func runPaired(data []byte, mount string, receive, syncSample bool) (string, error) {
	var p wifi.Pairing
	if json.Unmarshal(data, &p) != nil {
		return "", wifi.ErrPairing
	}
	timeout := wifi.SyncTimeout
	if receive || syncSample {
		timeout = 7 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if syncSample {
		return p.SyncSample(ctx, mount)
	}
	if receive {
		return p.ReceiveSample(ctx, mount)
	}
	return p.Sync(ctx, mount)
}

// Keep paths, keys, network addresses and untrusted text out of menu messages.
func message(err error) string {
	var cert *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.Is(err, wifi.ErrPairing):
		return "Pairing data is missing or invalid. Pair the Kobo again by USB."
	case errors.Is(err, wifi.ErrAccess):
		return "Hylla refused access. Pair the Kobo again by USB."
	case errors.Is(err, wifi.ErrUSB):
		return "Disconnect USB. Sync again on battery power."
	case errors.Is(err, wifi.ErrSleep):
		return "Sync stopped during sleep. Sync again while the Kobo is awake."
	case errors.Is(err, syscall.ENOSPC):
		return "Not enough space on the Kobo. Free space and retry the transfer on the Mac."
	case errors.Is(err, wifi.ErrStorage):
		return "Cannot verify Kobo storage. Disconnect USB and check the reader."
	case errors.Is(err, wifi.ErrScan):
		return "Cannot read the Hylla folder. Check the folder and its marker by USB."
	case errors.As(err, &cert):
		return "Cannot verify the Mac certificate. Check the Kobo clock and USB pairing."
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.ENETDOWN), errors.Is(err, syscall.EHOSTUNREACH):
		return "No connection to Hylla. Check Wi-Fi on the Kobo and the Mac."
	case errors.Is(err, syscall.ECONNREFUSED):
		return "Connection refused. Start the Hylla server on the Mac."
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "Hylla did not respond. Check Wi-Fi and the Mac server."
	case errors.Is(err, wifi.ErrInterrupted):
		return "Previous sync incomplete. Check the result on the Mac."
	case errors.Is(err, wifi.ErrInventory):
		return "Hylla rejected the inventory. Check the server log."
	default:
		return "Sync failed. Check the Mac server and the Kobo connection."
	}
}
