package gmaps

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"sync"
)

// IdentitySet tracks place keys and the preferred identity behind each alias.
type IdentitySet struct {
	mu   sync.RWMutex
	keys map[string]string
}

// NewIdentitySet creates an empty set.
func NewIdentitySet() *IdentitySet {
	return &IdentitySet{keys: make(map[string]string)}
}

// Clone creates an independent snapshot for a new discovery pass.
func (s *IdentitySet) Clone() *IdentitySet {
	if s == nil {
		return NewIdentitySet()
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return &IdentitySet{keys: maps.Clone(s.keys)}
}

// Add records a raw key supplied by a caller without field information.
func (s *IdentitySet) Add(key string) {
	if key = strings.TrimSpace(key); key == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.keys["raw:"+key] = ""
}

// Has accepts both typed keys and the raw identifiers used by older callers.
func (s *IdentitySet) Has(key string) bool {
	if key = strings.TrimSpace(key); key == "" {
		return false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.keys["url:"+placeURLKey(key)]; ok {
		return true
	}

	for _, prefix := range []string{"", "raw:", "place:", "data:", "cid:"} {
		if _, ok := s.keys[prefix+key]; ok {
			return true
		}
	}

	return false
}

// AddIfNotExists reserves a discovered URL before scheduling a detail job.
func (s *IdentitySet) AddIfNotExists(_ context.Context, link string) bool {
	if link = strings.TrimSpace(link); link == "" {
		return false
	}

	return s.addIfNew([]string{"url:" + placeURLKey(link)})
}

// HasEntry reports whether a saved result matches this entry.
func (s *IdentitySet) HasEntry(entry *Entry) bool {
	keys := entry.Identities()

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.matches(keys)
}

func (s *IdentitySet) matches(keys []string) bool {
	for _, key := range keys {
		_, raw, _ := strings.Cut(key, ":")
		if _, ok := s.keys["raw:"+raw]; ok {
			return true
		}

		if owner, ok := s.keys[key]; ok {
			// A shared alias cannot override two different IDs of the same kind.
			preferred := keys[0]
			kind, _, _ := strings.Cut(preferred, ":")
			ownerKind, _, _ := strings.Cut(owner, ":")

			return preferred == owner || kind != ownerKind
		}
	}

	return false
}

// AddEntry records stable keys only, after a result is written.
func (s *IdentitySet) AddEntry(entry *Entry) {
	keys := entry.Identities()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.record(keys)
}

func (s *IdentitySet) record(keys []string) {
	for _, key := range keys {
		s.keys[key] = keys[0]
	}
}

// AddSearchResult reports whether this result is new within a search.
// Only in-memory search results may fall back to name, address and coordinates.
func (s *IdentitySet) AddSearchResult(entry *Entry) bool {
	if entry == nil {
		return false
	}

	keys := entry.Identities()
	if len(keys) == 0 {
		keys = []string{fmt.Sprintf("business:%q:%q:%.7f:%.7f", entry.Title, entry.Address, entry.Latitude, entry.Longtitude)}
	}

	return s.addIfNew(keys)
}

func (s *IdentitySet) addIfNew(keys []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.matches(keys) {
		return false
	}

	s.record(keys)

	return true
}
