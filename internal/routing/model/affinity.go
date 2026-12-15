package model

import (
	"sync"
	"time"
)

const (
	// DefaultAffinityTTL is the conversation-to-deployment sticky window.
	DefaultAffinityTTL         = 30 * time.Minute
	maxAffinityEntries         = 4096
	affinityRefreshConcurrency = 64
	affinityRefreshPendingMax  = 512
)

// AffinityStore is the routing-facing conversation affinity store. Standard
// tier backs it with Redis so sticky routing survives across replicas.
type AffinityStore interface {
	Get(key string) string
	Record(key, deploymentID string)
}

type affinityEntry struct {
	deploymentID string
	expiresAt    time.Time
}

// AffinityCache remembers the last successful deployment per conversation so
// follow-up turns reuse the same provider prompt cache. It is best-effort and
// process-local; callers fall back to normal planning on a miss or expiry.
// The TTL is configurable by the gateway; Lite uses this in-memory store and
// Standard uses the Redis AffinityStore.
type AffinityCache struct {
	mu         sync.Mutex
	entries    map[string]affinityEntry
	ttl        time.Duration
	maxEntries int
	clock      func() time.Time
}

// NewAffinityCache builds a bounded conversation-affinity cache. A nil clock
// uses time.Now and a non-positive ttl uses the default 30 minutes.
func NewAffinityCache(ttl time.Duration, clock func() time.Time) *AffinityCache {
	if ttl <= 0 {
		ttl = DefaultAffinityTTL
	}
	if clock == nil {
		clock = time.Now
	}
	return &AffinityCache{entries: map[string]affinityEntry{}, ttl: ttl, maxEntries: maxAffinityEntries, clock: clock}
}

// Get returns the remembered deployment for key, or "" when absent or expired.
func (c *AffinityCache) Get(key string) string {
	if c == nil || key == "" {
		return ""
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return ""
	}
	if !entry.expiresAt.After(now) {
		delete(c.entries, key)
		return ""
	}
	return entry.deploymentID
}

// Record stores deploymentID as the sticky choice for key until the TTL.
func (c *AffinityCache) Record(key, deploymentID string) {
	if c == nil || key == "" || deploymentID == "" {
		return
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		for existing, entry := range c.entries {
			if !entry.expiresAt.After(now) {
				delete(c.entries, existing)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for existing := range c.entries {
				delete(c.entries, existing)
				break
			}
		}
	}
	c.entries[key] = affinityEntry{deploymentID: deploymentID, expiresAt: now.Add(c.ttl)}
}

// recordIfAbsent stores a refreshed remote value only when no live local value
// already exists, so a write-through Record cannot be overwritten by an older
// background read.
func (c *AffinityCache) recordIfAbsent(key, deploymentID string) {
	if c == nil || key == "" || deploymentID == "" {
		return
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok && entry.expiresAt.After(now) {
		return
	}
	if len(c.entries) >= c.maxEntries {
		for existing, entry := range c.entries {
			if !entry.expiresAt.After(now) {
				delete(c.entries, existing)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for existing := range c.entries {
				delete(c.entries, existing)
				break
			}
		}
	}
	c.entries[key] = affinityEntry{deploymentID: deploymentID, expiresAt: now.Add(c.ttl)}
}

// LayeredAffinityStore keeps a process-local cache in front of a shared
// remote store such as Redis. Reads never block on the remote coordinator:
// local hits return immediately, misses trigger one bounded background refresh
// per key, and the next request observes the refreshed value. Writes update
// both layers (local immediately, remote write-through).
type LayeredAffinityStore struct {
	local        *AffinityCache
	remote       AffinityStore
	refreshSlots chan struct{}
	mu           sync.Mutex
	pending      map[string]struct{}
}

func NewLayeredAffinityStore(ttl time.Duration, clock func() time.Time, remote AffinityStore) *LayeredAffinityStore {
	return &LayeredAffinityStore{
		local:        NewAffinityCache(ttl, clock),
		remote:       remote,
		refreshSlots: make(chan struct{}, affinityRefreshConcurrency),
		pending:      map[string]struct{}{},
	}
}

// Get returns the locally cached deployment, or schedules a background remote
// refresh on a miss and returns "" (a normal affinity miss for this turn).
func (s *LayeredAffinityStore) Get(key string) string {
	if s == nil || key == "" {
		return ""
	}
	if value := s.local.Get(key); value != "" {
		return value
	}
	s.refresh(key)
	return ""
}

func (s *LayeredAffinityStore) refresh(key string) {
	if s.remote == nil {
		return
	}
	select {
	case s.refreshSlots <- struct{}{}:
	default:
		return
	}
	s.mu.Lock()
	if _, exists := s.pending[key]; exists || len(s.pending) >= affinityRefreshPendingMax {
		s.mu.Unlock()
		<-s.refreshSlots
		return
	}
	s.pending[key] = struct{}{}
	s.mu.Unlock()
	go func() {
		defer func() {
			_ = recover()
			s.mu.Lock()
			delete(s.pending, key)
			s.mu.Unlock()
			<-s.refreshSlots
		}()
		if value := s.remote.Get(key); value != "" {
			s.local.recordIfAbsent(key, value)
		}
	}()
}

// Record updates the local cache immediately and writes through to the remote
// store so other replicas can discover the affinity.
func (s *LayeredAffinityStore) Record(key, deploymentID string) {
	if s == nil || key == "" || deploymentID == "" {
		return
	}
	s.local.Record(key, deploymentID)
	if s.remote != nil {
		s.remote.Record(key, deploymentID)
	}
}
