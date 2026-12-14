package model

import (
	"testing"
	"time"
)

func TestUnavailableCacheMarkReasonClearAndExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	cache := NewUnavailableCache(time.Minute, func() time.Time { return now })
	if _, ok := cache.Reason("tenant\x00v1\x00dep"); ok {
		t.Fatal("empty cache reported unavailable")
	}
	if !cache.Mark("tenant\x00v1\x00dep", "no_channel") {
		t.Fatal("first mark must report change")
	}
	if cache.Mark("tenant\x00v1\x00dep", "no_channel") {
		t.Fatal("identical refresh reported change")
	}
	if reason, ok := cache.Reason("tenant\x00v1\x00dep"); !ok || reason != "no_channel" {
		t.Fatalf("reason = %q,%v", reason, ok)
	}
	if !cache.Mark("tenant\x00v1\x00dep", "model_not_found") {
		t.Fatal("reason change must report change")
	}
	cache.Clear("tenant\x00v1\x00dep")
	if _, ok := cache.Reason("tenant\x00v1\x00dep"); ok {
		t.Fatal("clear did not remove entry")
	}
	cache.Mark("tenant\x00v1\x00dep", "no_channel")
	now = now.Add(time.Minute)
	if _, ok := cache.Reason("tenant\x00v1\x00dep"); ok {
		t.Fatal("expired entry still active")
	}
	var nilCache *UnavailableCache
	nilCache.Mark("k", "r")
	if nilCache.Mark("k", "r") {
		t.Fatal("nil cache reported change")
	}
}
