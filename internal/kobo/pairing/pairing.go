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
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", p, err
	}
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		os.Remove(path)
		return "", p, err
	}
	return id, wifi.Pairing{Address: address, Certificate: der, Key: key}, nil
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

func (s Store) Load(id string) (Server, error) {
	return s.load(id, false)
}

func (s Store) load(id string, allowExpired bool) (Server, error) {
	path, err := s.path(id)
	if err != nil {
		return Server{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return Server{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16384 {
		return Server{}, errors.New("unsafe pairing file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Server{}, err
	}
	var c credentials
	if json.Unmarshal(data, &c) != nil || !local(c.Address) || len(c.PrivateKey) != ed25519.PrivateKeySize {
		return Server{}, errors.New("invalid pairing file")
	}
	cert, err := x509.ParseCertificate(c.Certificate)
	if err != nil || !c.PrivateKey.Public().(ed25519.PublicKey).Equal(cert.PublicKey) || cert.VerifyHostname(c.Address.Addr().String()) != nil || (!allowExpired && time.Now().After(cert.NotAfter)) {
		return Server{}, errors.New("invalid or expired pairing certificate")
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
	var match string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		if _, err := s.path(id); err != nil {
			continue
		}
		server, err := s.load(id, true)
		if err != nil {
			return "", err
		}
		matchesKey := server.Authorize("Bearer " + p.Key)
		matchesCert := bytes.Equal(server.Certificate.Certificate[0], p.Certificate)
		if matchesKey || matchesCert {
			if !matchesKey || !matchesCert || server.Address != p.Address {
				return "", errors.New("the Kobo and Mac pairing records disagree")
			}
			if match != "" {
				return "", errors.New("more than one Mac record matches this pairing")
			}
			match = id
		}
	}
	return match, nil
}
