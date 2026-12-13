// Package pairing manages the desktop half of a USB pairing.
package pairing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

// Only the reader needs the bearer key. The Mac stores its digest.
type credentials struct {
	Address       netip.AddrPort
	Certificate   []byte
	PrivateKey    ed25519.PrivateKey
	Authorization [sha256.Size]byte
}

type Store struct{ Directory string }

func Local() (Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(base, "Hylla", "Pairings")}, nil
}

func (s Store) path(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id || !filepath.IsAbs(s.Directory) {
		return "", errors.New("invalid pairing ID or directory")
	}
	return filepath.Join(s.Directory, id+".json"), nil
}

func local(addr netip.AddrPort) bool {
	ip := addr.Addr()
	return ip.Is4() && (ip.IsPrivate() || ip.IsLoopback()) && addr.Port() != 0
}

func NewCertificate(ip net.IP, expires time.Time) ([]byte, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		IPAddresses: []net.IP{ip}, NotBefore: time.Now().Add(-time.Hour), NotAfter: expires,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	return der, priv, err
}

func (s Store) Create(address netip.AddrPort) (string, wifi.Pairing, error) {
	var p wifi.Pairing
	if !local(address) {
		return "", p, errors.New("use a private IPv4 address and a nonzero port")
	}
	id := uuid.New().String()
	path, err := s.path(id)
	if err != nil {
		return "", p, err
	}
	der, priv, err := NewCertificate(address.Addr().AsSlice(), time.Now().AddDate(1, 0, 0))
	if err != nil {
		return "", p, err
	}
	key := rand.Text()
	c := credentials{address, der, priv, sha256.Sum256([]byte("Bearer " + key))}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return "", p, err
	}
	if err := writeCredentials(path, c); err != nil {
		return "", p, err
	}
	return id, wifi.Pairing{Address: address, Certificate: der, Key: key}, nil
}

func writeCredentials(path string, c credentials) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pairing-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Publish the complete file without replacing an existing record.
	return os.Link(f.Name(), path)
}

func (s Store) Revoke(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

type Server struct {
	Address     netip.AddrPort
	Certificate tls.Certificate
	Authorize   func(string) bool
}

var errMalformedCredentials = errors.New("invalid pairing file")

func readCredentials(path string) (credentials, os.FileInfo, error) {
	var c credentials
	info, err := os.Lstat(path)
	if err != nil {
		return c, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16384 {
		return c, nil, errors.New("unsafe pairing file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return c, nil, err
	}
	if json.Unmarshal(data, &c) != nil {
		return c, info, errMalformedCredentials
	}
	return c, info, nil
}

func (c credentials) validate(allowExpired bool) error {
	if !local(c.Address) || len(c.PrivateKey) != ed25519.PrivateKeySize {
		return errMalformedCredentials
	}
	cert, err := x509.ParseCertificate(c.Certificate)
	if err != nil || !c.PrivateKey.Public().(ed25519.PublicKey).Equal(cert.PublicKey) || cert.VerifyHostname(c.Address.Addr().String()) != nil || (!allowExpired && time.Now().After(cert.NotAfter)) {
		return errors.New("invalid or expired pairing certificate")
	}
	return nil
}

func (s Store) Load(id string) (Server, error) {
	path, err := s.path(id)
	if err != nil {
		return Server{}, err
	}
	c, info, err := readCredentials(path)
	if err != nil {
		return Server{}, err
	}
	if err := c.validate(false); err != nil {
		return Server{}, err
	}
	return Server{Address: c.Address, Certificate: tls.Certificate{Certificate: [][]byte{c.Certificate}, PrivateKey: c.PrivateKey},
		Authorize: func(header string) bool {
			// Recheck the file for every request so revocation affects a running server.
			current, err := os.Lstat(path)
			if err != nil || !os.SameFile(info, current) || current.Mode().Perm()&0077 != 0 {
				return false
			}
			hash := sha256.Sum256([]byte(header))
			return subtle.ConstantTimeCompare(hash[:], c.Authorization[:]) == 1
		}}, nil
}

// MatchingID also locates expired records for removal. Never select a
// desktop pairing from an ID supplied by the reader.
func (s Store) MatchingID(p wifi.Pairing) (string, error) {
	entries, err := os.ReadDir(s.Directory)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte("Bearer " + p.Key))
	var match string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		path, err := s.path(id)
		if err != nil {
			continue
		}
		c, info, err := readCredentials(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil && !errors.Is(err, errMalformedCredentials) {
			return "", err
		}
		matchesKey := subtle.ConstantTimeCompare(hash[:], c.Authorization[:]) == 1
		matchesCert := len(p.Certificate) != 0 && bytes.Equal(c.Certificate, p.Certificate)
		if !matchesKey && !matchesCert {
			continue
		}
		if err != nil {
			return "", err
		}
		if !matchesKey || !matchesCert || c.Address != p.Address {
			return "", errors.New("the Kobo and Mac pairing records disagree")
		}
		if err := c.validate(true); err != nil {
			return "", err
		}
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, current) || current.Mode().Perm()&0077 != 0 {
			return "", errors.New("pairing file changed during lookup")
		}
		if match != "" {
			return "", errors.New("more than one Mac record matches this pairing")
		}
		match = id
	}
	return match, nil
}
