package model

import (
	"testing"
	"time"
)

func TestAffinityCacheRecordGetExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	cache := NewAffinityCache(time.Minute, func() time.Time { return now })
	if got := cache.Get("session-a"); got != "" {
		t.Fatalf("empty cache = %q", got)
	}
	cache.Record("session-a", "deployment-a")
	if got := cache.Get("session-a"); got != "deployment-a" {
		t.Fatalf("Get = %q, want deployment-a", got)
	}
	now = now.Add(time.Minute)
	if got := cache.Get("session-a"); got != "" {
		t.Fatalf("expired entry = %q, want empty", got)
	}
}

func TestAffinityCacheBoundedAndNilSafe(t *testing.T) {
	var nilCache *AffinityCache
	nilCache.Record("k", "d")
	if nilCache.Get("k") != "" {
		t.Fatal("nil cache returned an entry")
	}
	now := time.Unix(100, 0)
	cache := NewAffinityCache(time.Minute, func() time.Time { return now })
	cache.maxEntries = 2
	cache.Record("a", "d1")
	cache.Record("b", "d2")
	cache.Record("c", "d3")
	cache.mu.Lock()
	length := len(cache.entries)
	cache.mu.Unlock()
	if length > 2 {
		t.Fatalf("entries = %d, want <= 2", length)
	}
}
