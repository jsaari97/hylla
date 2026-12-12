package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sync"

	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

// One temporary pairing and one sample per server process.
type session struct {
	mu        sync.Mutex
	size      int64
	digest    string
	pending   bool
	requested bool
	receipt   string
	queued    bool
	issued    bool
}

func newSession(sample []byte) *session {
	return &session{size: int64(len(sample)), digest: fmt.Sprintf("%x", sha256.Sum256(sample)), pending: len(sample) > 0}
}

func (s *session) offer(download bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending && download {
		s.requested = true
	}
	return s.pending
}

func (s *session) accept(inv wifi.Inventory) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	present := slices.Contains(inv.IDs, wifi.SampleID)
	if inv.Result != wifi.Verified && inv.Receipt != "" {
		return false
	}
	switch inv.Result {
	case "":
	case wifi.Verified, wifi.Present:
		if !s.pending || !present {
			return false
		}
		// A matching USB file or a lost verification report cannot grant ownership.
		if inv.Result == wifi.Verified {
			receipt, err := hex.DecodeString(inv.Receipt)
			if !s.requested || err != nil || len(receipt) != sha256.Size {
				return false
			}
			s.receipt = inv.Receipt
		}
		s.pending = false
	case wifi.Removed, wifi.Absent:
		if !s.issued || present {
			return false
		}
	default:
		return false
	}
	if !present {
		s.receipt = ""
		s.queued = false
		s.issued = false
	}
	return true
}

func (s *session) queueRemoval() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.receipt == "" || s.queued || s.issued {
		return false
	}
	s.queued = true
	return true
}

// Never replay a destructive command automatically after a lost response.
func (s *session) claim() *wifi.Removal {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.queued {
		return nil
	}
	s.queued = false
	s.issued = true
	return &wifi.Removal{ID: wifi.SampleID, Size: s.size, Digest: s.digest, Receipt: s.receipt}
}
