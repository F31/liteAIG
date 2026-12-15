package backpressure

import (
	"context"
	"sync"
	"time"
)

const (
	DefaultTenantMaxConcurrent = 64
	DefaultTenantMaxQueue      = 8
	DefaultTenantQueueTimeout  = time.Second
	defaultMaxBulkheadKeys     = 4096
)

// KeyedConfig bounds one keyed bulkhead (for example tenant+project+model).
type KeyedConfig struct {
	PerKey  Config
	MaxKeys int
}

type KeyedLimiter struct {
	perKey  Config
	maxKeys int

	mu       sync.Mutex
	limiters map[string]*Limiter
}

func DefaultTenantKeyedConfig() KeyedConfig {
	return KeyedConfig{
		PerKey: Config{
			MaxConcurrent: DefaultTenantMaxConcurrent,
			MaxQueue:      DefaultTenantMaxQueue,
			QueueTimeout:  DefaultTenantQueueTimeout,
		},
		MaxKeys: defaultMaxBulkheadKeys,
	}
}

func NewKeyed(cfg KeyedConfig) (*KeyedLimiter, error) {
	if _, err := New(cfg.PerKey); err != nil {
		return nil, err
	}
	if cfg.MaxKeys <= 0 {
		cfg.MaxKeys = defaultMaxBulkheadKeys
	}
	return &KeyedLimiter{perKey: cfg.PerKey, maxKeys: cfg.MaxKeys, limiters: map[string]*Limiter{}}, nil
}

// Acquire reserves a slot in the bulkhead for key. Each key gets its own
// bounded concurrency/queue budget so one tenant/model cannot starve others.
func (k *KeyedLimiter) Acquire(ctx context.Context, key string) (func(), error) {
	if k == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	k.mu.Lock()
	limiter, ok := k.limiters[key]
	if !ok {
		if len(k.limiters) >= k.maxKeys {
			k.evictIdleLocked()
		}
		if len(k.limiters) >= k.maxKeys {
			k.mu.Unlock()
			return nil, ErrOverloaded
		}
		limiter = &Limiter{
			maxConcurrent: k.perKey.MaxConcurrent,
			maxQueue:      k.perKey.MaxQueue,
			queueTimeout:  k.perKey.QueueTimeout,
		}
		k.limiters[key] = limiter
	}
	k.mu.Unlock()
	release, err := limiter.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	return release, nil
}

func (k *KeyedLimiter) evictIdleLocked() {
	for key, limiter := range k.limiters {
		stats := limiter.Stats()
		if stats.Active == 0 && stats.Queued == 0 {
			delete(k.limiters, key)
			return
		}
	}
}
