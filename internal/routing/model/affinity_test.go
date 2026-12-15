package model

import (
	"sync"
	"testing"
	"time"
)

type remoteAffinityStub struct {
	mu      sync.Mutex
	values  map[string]string
	gets    int
	records int
}

func (r *remoteAffinityStub) Get(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gets++
	return r.values[key]
}

func (r *remoteAffinityStub) Record(key, deploymentID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records++
	if r.values == nil {
		r.values = map[string]string{}
	}
	r.values[key] = deploymentID
}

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

func TestLayeredAffinityStoreLocalHitAndBackgroundRefresh(t *testing.T) {
	now := time.Unix(100, 0)
	remote := &remoteAffinityStub{values: map[string]string{"session-a": "deployment-a"}}
	store := NewLayeredAffinityStore(time.Minute, func() time.Time { return now }, remote)
	// Cold local miss returns empty immediately and refreshes in the background.
	if got := store.Get("session-a"); got != "" {
		t.Fatalf("cold Get = %q, want empty", got)
	}
	deadline := time.Now().Add(time.Second)
	for {
		remote.mu.Lock()
		gets := remote.gets
		remote.mu.Unlock()
		if gets == 1 && store.local.Get("session-a") == "deployment-a" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background refresh did not populate local cache")
		}
		time.Sleep(time.Millisecond)
	}
	// Local hit must not call the remote store again.
	if got := store.Get("session-a"); got != "deployment-a" {
		t.Fatalf("warm Get = %q", got)
	}
	time.Sleep(10 * time.Millisecond)
	remote.mu.Lock()
	gets := remote.gets
	records := remote.records
	remote.mu.Unlock()
	if gets != 1 {
		t.Fatalf("remote gets = %d, want 1", gets)
	}
	// Record is visible locally immediately and written through remotely.
	store.Record("session-b", "deployment-b")
	if got := store.Get("session-b"); got != "deployment-b" {
		t.Fatalf("recorded Get = %q", got)
	}
	remote.mu.Lock()
	written := remote.values["session-b"]
	recordCalls := remote.records
	remote.mu.Unlock()
	if written != "deployment-b" || recordCalls != records+1 {
		t.Fatalf("remote record = %q calls=%d", written, recordCalls)
	}
}
