package backpressure

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestKeyedLimiterIsolatesKeysAndBoundsEachKey(t *testing.T) {
	limiter, err := NewKeyed(KeyedConfig{
		PerKey:  Config{MaxConcurrent: 1, MaxQueue: 0},
		MaxKeys: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	releaseA, err := limiter.Acquire(ctx, "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	// A different tenant/model key still has a free slot.
	releaseB, err := limiter.Acquire(ctx, "tenant-b")
	if err != nil {
		t.Fatalf("independent key rejected: %v", err)
	}
	// The same key is bounded.
	if _, err := limiter.Acquire(ctx, "tenant-a"); !errors.Is(err, ErrOverloaded) {
		t.Fatalf("same-key overload err = %v", err)
	}
	releaseA()
	releaseB()
	releaseC, err := limiter.Acquire(ctx, "tenant-a")
	if err != nil {
		t.Fatalf("released key rejected: %v", err)
	}
	releaseC()
}

func TestKeyedLimiterEvictsIdleKeys(t *testing.T) {
	limiter, err := NewKeyed(KeyedConfig{
		PerKey:  Config{MaxConcurrent: 1, MaxQueue: 0},
		MaxKeys: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	releaseA, err := limiter.Acquire(ctx, "key-a")
	if err != nil {
		t.Fatal(err)
	}
	releaseA()
	if releaseB, err := limiter.Acquire(ctx, "key-b"); err != nil {
		t.Fatalf("idle key was not evicted: %v", err)
	} else {
		releaseB()
	}
	// An active key cannot be evicted, so a new key is rejected at capacity.
	releaseHold, err := limiter.Acquire(ctx, "key-c")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire(ctx, "key-d"); !errors.Is(err, ErrOverloaded) {
		t.Fatalf("capacity err = %v", err)
	}
	releaseHold()
}

func TestKeyedLimiterQueueTimeout(t *testing.T) {
	limiter, err := NewKeyed(KeyedConfig{
		PerKey: Config{MaxConcurrent: 1, MaxQueue: 1, QueueTimeout: 20 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	release, err := limiter.Acquire(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire(ctx, "key"); !errors.Is(err, ErrQueueTimeout) {
		t.Fatalf("timeout err = %v", err)
	}
	release()
}
