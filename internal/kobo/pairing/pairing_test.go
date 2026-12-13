package pairing

import (
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteCredentialsPreservesExistingRecord(t *testing.T) {
	store := Store{Directory: t.TempDir()}
	id, p, err := store.Create(netip.MustParseAddrPort("127.0.0.1:8080"))
	if err != nil {
		t.Fatal(err)
	}
	path, err := store.path(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeCredentials(path, credentials{}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second write returned %v", err)
	}
	server, err := store.Load(id)
	if err != nil || !server.Authorize("Bearer "+p.Key) {
		t.Fatalf("original record is unavailable: %v", err)
	}
	entries, err := os.ReadDir(store.Directory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only the published record: %v, %v", entries, err)
	}
}

func TestMatchingIDWithDamagedRecord(t *testing.T) {
	store := Store{Directory: t.TempDir()}
	id, p, err := store.Create(netip.MustParseAddrPort("127.0.0.1:8080"))
	if err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(store.Directory, "00000000-0000-0000-0000-000000000001.json")
	if err := os.WriteFile(damaged, []byte(`{"Address":`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := store.MatchingID(p); err != nil || got != id {
		t.Fatalf("lookup returned %q, %v", got, err)
	}

	if err := os.Remove(damaged); err != nil {
		t.Fatal(err)
	}
	if err := writeCredentials(damaged, credentials{Certificate: p.Certificate}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.MatchingID(p); err == nil || got != "" {
		t.Fatalf("lookup accepted a conflicting record: %q, %v", got, err)
	}
}
