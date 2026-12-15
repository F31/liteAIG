package app

import (
	"context"
	"sync"
	"time"

	"github.com/F31/liteAIG/internal/kernel/runtime"
)

const (
	routeProbeRefreshTimeout = 5 * time.Second
	routeProbeCacheLimit     = 512
)

// routeHealthProbe is the pipeline's provider-health boundary. Production uses
// an asynchronous cached prober so slow upstreams never block routing; tests
// can supply a deterministic implementation.
type routeHealthProbe interface {
	Healthy(provider runtime.Provider, credential runtime.Credential) bool
}

type providerHealthProbe struct {
	probe probeFunc
	cache *routeProbeCache
}

func newProviderHealthProbe(probe probeFunc, now func() time.Time, ttl time.Duration) routeHealthProbe {
	if probe == nil {
		return nil
	}
	return &providerHealthProbe{probe: probe, cache: newRouteProbeCache(now, ttl)}
}

func (p *providerHealthProbe) Healthy(provider runtime.Provider, credential runtime.Credential) bool {
	if p == nil || p.probe == nil {
		return true
	}
	key := provider.Type + "\x00" + provider.Endpoint + "\x00" + credential.SecretRef
	return p.cache.healthy(key, func(ctx context.Context) (bool, string) {
		return p.probe(ctx, provider.Type, provider.Endpoint, credential.SecretRef)
	})
}

type routeProbeEntry struct {
	healthy    bool
	expiresAt  time.Time
	refreshing bool
}

// routeProbeCache serves the last known provider health to the request path and
// refreshes stale entries in the background. Slow or hung upstream probes can
// never block routing; callers use stale/default-healthy until refresh lands.
type routeProbeCache struct {
	mu      sync.Mutex
	entries map[string]routeProbeEntry
	now     func() time.Time
	ttl     time.Duration
}

func newRouteProbeCache(now func() time.Time, ttl time.Duration) *routeProbeCache {
	if now == nil {
		now = time.Now
	}
	if ttl <= 0 {
		ttl = providerProbeTTL
	}
	return &routeProbeCache{entries: map[string]routeProbeEntry{}, now: now, ttl: ttl}
}

// healthy returns the cached state and triggers at most one background refresh
// per key when the entry is missing or expired.
func (c *routeProbeCache) healthy(key string, probe func(context.Context) (bool, string)) bool {
	if c == nil || probe == nil {
		return true
	}
	now := c.now()
	c.mu.Lock()
	entry, ok := c.entries[key]
	if ok {
		healthy := entry.healthy
		if now.Before(entry.expiresAt) || entry.refreshing {
			c.mu.Unlock()
			return healthy
		}
		entry.refreshing = true
		c.entries[key] = entry
		c.mu.Unlock()
		c.refresh(key, probe)
		return healthy
	}
	// Cold start: assume healthy while the first probe runs off-path.
	c.entries[key] = routeProbeEntry{healthy: true, refreshing: true}
	c.mu.Unlock()
	c.refresh(key, probe)
	return true
}

func (c *routeProbeCache) refresh(key string, probe func(context.Context) (bool, string)) {
	go func() {
		healthy := true
		defer func() {
			// A panicking probe must not leave the key stuck in refreshing.
			_ = recover()
			now := c.now()
			c.mu.Lock()
			c.entries[key] = routeProbeEntry{healthy: healthy, expiresAt: now.Add(c.ttl)}
			c.pruneLocked(now)
			c.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), routeProbeRefreshTimeout)
		defer cancel()
		healthy, _ = probe(ctx)
	}()
}

func (c *routeProbeCache) pruneLocked(now time.Time) {
	if len(c.entries) <= routeProbeCacheLimit {
		return
	}
	for key, entry := range c.entries {
		if !entry.refreshing && !now.Before(entry.expiresAt) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) > routeProbeCacheLimit {
		c.entries = map[string]routeProbeEntry{}
	}
}
