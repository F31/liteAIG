package model

import (
	"sync"
	"time"
)

const (
	// DefaultAffinityTTL is the conversation-to-deployment sticky window.
	DefaultAffinityTTL = 30 * time.Minute
	defaultAffinityTTL = DefaultAffinityTTL
	maxAffinityEntries = 4096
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
// shortcut: fixed 30m TTL; make it policy-configurable when tenants need tuning.
// Lite uses this in-memory store; Standard uses the Redis AffinityStore.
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
		ttl = defaultAffinityTTL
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
