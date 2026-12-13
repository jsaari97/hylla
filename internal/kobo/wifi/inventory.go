// Package wifi implements reader inventory and test transfers.
package wifi

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jsaari97/hylla/internal/kobo/managed"
)

const (
	SyncTimeout         = 15 * time.Minute
	PreparationTimeout  = 2 * time.Minute
	TransferIdleTimeout = 30 * time.Second
)

var (
	ErrPairing   = errors.New("invalid pairing")
	ErrAccess    = errors.New("pairing rejected")
	ErrScan      = errors.New("cannot scan the Hylla folder")
	ErrInventory = errors.New("inventory was not accepted")
)

type Pairing struct {
	Address     netip.AddrPort `json:"address"`
	Certificate []byte         `json:"certificate"`
	Key         string         `json:"key"`
}

type Inventory struct {
	Receipt string   `json:"receipt,omitempty"`
	Result  string   `json:"result,omitempty"`
	IDs     []string `json:"ids"`
}

func openBooks(mount string) (*os.Root, error) {
	root, err := os.OpenRoot(mount)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return managed.Open(root, false)
}

// Scan requires a marked folder even when the reader has no books.
func Scan(ctx context.Context, mount string) (Inventory, error) {
	dir, err := openBooks(mount)
	if err != nil {
		return Inventory{}, err
	}
	defer dir.Close()
	files, err := managed.Files(ctx, dir)
	if err != nil {
		return Inventory{}, err
	}
	ids := make([]string, 0, len(files))
	for _, name := range files {
		ids = append(ids, strings.TrimSuffix(name, filepath.Ext(name)))
	}
	slices.Sort(ids)
	return Inventory{IDs: slices.Compact(ids)}, nil
}

func (p Pairing) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	cert, err := x509.ParseCertificate(p.Certificate)
	if err != nil || !p.Address.IsValid() || p.Key == "" {
		return nil, ErrPairing
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots}, DisableKeepAlives: true,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: PreparationTimeout,
	}
	client := http.Client{Transport: transport, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if path == "/v2/sync" {
		client.Timeout = SyncTimeout
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://"+p.Address.String()+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		resp.Body.Close()
		return nil, ErrAccess
	}
	return resp, nil
}

func (p Pairing) Report(ctx context.Context, mount string) error {
	return p.report(ctx, mount, "", "")
}

func (p Pairing) report(ctx context.Context, mount, result, receipt string) error {
	inventory, err := Scan(ctx, mount)
	if err != nil {
		return errors.Join(ErrScan, err)
	}
	inventory.Result = result
	inventory.Receipt = receipt
	data, err := json.Marshal(inventory)
	if err != nil {
		return err
	}
	resp, err := p.request(ctx, http.MethodPost, "/v1/inventory", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return ErrInventory
	}
	return nil
}
