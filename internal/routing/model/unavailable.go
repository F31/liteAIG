package model

import (
	"sync"
	"time"
)

const (
	// DefaultUnavailableTTL is the deployment cooldown window after a
	// deployment-scoped failure (no channel / model not found).
	DefaultUnavailableTTL = 60 * time.Second
	maxUnavailableEntries = 4096
)

// UnavailableStore is the routing-facing cooldown store. Standard tier backs
// it with Redis so all replicas avoid a broken deployment together.
type UnavailableStore interface {
	Mark(key, reason string) bool
	Reason(key string) (string, bool)
	Clear(key string)
}

// UnavailableBatchReasoner is an optional capability for stores backed by a
// remote coordinator. Batching avoids one network round trip per deployment
// when building a route plan; implementations must preserve fail-open behavior.
type UnavailableBatchReasoner interface {
	Reasons(keys []string) map[string]string
}

type unavailableEntry struct {
	reason    string
	expiresAt time.Time
}

// UnavailableCache remembers deployments whose provider recently reported a
// deployment-scoped failure (no channel, model not found) so the planner
// deprioritizes them for a short TTL instead of burning every request on them.
// The TTL is configurable by the gateway; Lite uses this in-memory store and
// Standard uses the Redis UnavailableStore.
type UnavailableCache struct {
	mu         sync.Mutex
	entries    map[string]unavailableEntry
	ttl        time.Duration
	maxEntries int
	clock      func() time.Time
}

// NewUnavailableCache builds a bounded cooldown cache. A non-positive ttl uses
// the 60s default and a nil clock uses time.Now.
func NewUnavailableCache(ttl time.Duration, clock func() time.Time) *UnavailableCache {
	if ttl <= 0 {
		ttl = DefaultUnavailableTTL
	}
	if clock == nil {
		clock = time.Now
	}
	return &UnavailableCache{entries: map[string]unavailableEntry{}, ttl: ttl, maxEntries: maxUnavailableEntries, clock: clock}
}

// Mark records reason for key until the TTL. It reports true only when the
// entry is new or its reason changed.
func (c *UnavailableCache) Mark(key, reason string) bool {
	if c == nil || key == "" || reason == "" {
		return false
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.entries[key]; ok && existing.expiresAt.After(now) && existing.reason == reason {
		existing.expiresAt = now.Add(c.ttl)
		c.entries[key] = existing
		return false
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		for existingKey, entry := range c.entries {
			if !entry.expiresAt.After(now) {
				delete(c.entries, existingKey)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for existingKey := range c.entries {
				delete(c.entries, existingKey)
				break
			}
		}
	}
	c.entries[key] = unavailableEntry{reason: reason, expiresAt: now.Add(c.ttl)}
	return true
}

// Reason returns the active cooldown reason for key.
func (c *UnavailableCache) Reason(key string) (string, bool) {
	if c == nil || key == "" {
		return "", false
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !entry.expiresAt.After(now) {
		delete(c.entries, key)
		return "", false
	}
	return entry.reason, true
}

// Clear removes a cooldown after a successful request to the deployment.
func (c *UnavailableCache) Clear(key string) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}
