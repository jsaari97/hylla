package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func TestMessages(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{wifi.ErrAccess, "refused access"},
		{wifi.ErrScan, "folder"},
		{wifi.ErrInventory, "inventory"},
		{wifi.ErrPairing, "Pairing data"},
		{&tls.CertificateVerificationError{Err: errors.New("private")}, "certificate"},
		{syscall.ENETUNREACH, "Wi-Fi"},
		{syscall.EHOSTUNREACH, "Wi-Fi"},
		{syscall.ENOSPC, "Not enough space"},
		{syscall.ECONNREFUSED, "Start"},
		{context.DeadlineExceeded, "did not respond"},
		{errors.New("private"), "Sync failed"},
	} {
		got := message(&url.Error{Op: "POST", URL: "private", Err: test.err})
		if !strings.Contains(got, test.want) || strings.Contains(got, "private") {
			t.Fatal(got)
		}
	}
}
