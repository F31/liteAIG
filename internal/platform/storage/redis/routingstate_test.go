package redis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/resilience/credentialpool"
)

func TestRedisRoutingStoresFailOpenAndReportErrors(t *testing.T) {
	client := testClient(t)
	closed, err := Open(context.Background(), Config{Addr: os.Getenv("LITEAIG_TEST_REDIS_ADDR")})
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	ops := map[string]int{}
	observe := func(op string, err error) {
		if err != nil {
			ops[op]++
		}
	}
	affinity := NewRedisAffinityStore(closed, time.Minute)
	affinity.SetErrorObserver(observe)
	if affinity.Get("key") != "" {
		t.Fatal("failed affinity Get must fail open to miss")
	}
	affinity.Record("key", "dep")
	unavailable := NewRedisUnavailableStore(closed, time.Minute)
	unavailable.SetErrorObserver(observe)
	if unavailable.Mark("key", "no_channel") {
		t.Fatal("failed unavailable Mark must fail open")
	}
	if _, ok := unavailable.Reason("key"); ok {
		t.Fatal("failed unavailable Reason must fail open")
	}
	unavailable.Clear("key")
	quota := NewRedisQuotaStore(closed, time.Now)
	quota.SetErrorObserver(observe)
	if quota.Used("t", "c", time.Hour) != 0 {
		t.Fatal("failed quota Used must fail open to 0")
	}
	quota.Add("t", "c", time.Hour, 10)
	for _, op := range []string{"affinity.get", "affinity.record", "unavailable.mark", "unavailable.reason", "unavailable.clear", "quota.get", "quota.add"} {
		if ops[op] == 0 {
			t.Fatalf("missing error report for %s: %v", op, ops)
		}
	}
	// A missing key is not an error.
	openOps := 0
	fresh := NewRedisAffinityStore(client, time.Minute)
	fresh.SetErrorObserver(func(string, error) { openOps++ })
	_ = fresh.Get(t.Name() + "-missing")
	if openOps != 0 {
		t.Fatalf("redis.Nil reported as error: %d", openOps)
	}
}

func TestRedisAffinityStoreRoundTrip(t *testing.T) {
	client := testClient(t)
	store := NewRedisAffinityStore(client, time.Minute)
	key := t.Name() + "-" + time.Now().Format("150405.000000000")
	if got := store.Get(key); got != "" {
		t.Fatalf("missing key = %q", got)
	}
	store.Record(key, "deployment-a")
	if got := store.Get(key); got != "deployment-a" {
		t.Fatalf("Get = %q", got)
	}
	store.Record(key, "deployment-b")
	if got := store.Get(key); got != "deployment-b" {
		t.Fatalf("overwrite Get = %q", got)
	}
	t.Cleanup(func() {
		_ = client.Del(context.Background(), "liteaig:routing:affinity:"+encodedKey(key)).Err()
	})
	var nilStore *RedisAffinityStore
	nilStore.Record(key, "x")
	if nilStore.Get(key) != "" {
		t.Fatal("nil store returned value")
	}
}

func TestRedisUnavailableStoreMarkReasonClear(t *testing.T) {
	client := testClient(t)
	store := NewRedisUnavailableStore(client, time.Minute)
	key := t.Name() + "-" + time.Now().Format("150405.000000000")
	t.Cleanup(func() {
		_ = client.Del(context.Background(), "liteaig:routing:unavailable:"+encodedKey(key)).Err()
	})
	if !store.Mark(key, "no_channel") {
		t.Fatal("first mark must report change")
	}
	if store.Mark(key, "no_channel") {
		t.Fatal("identical refresh reported change")
	}
	if !store.Mark(key, "model_not_found") {
		t.Fatal("reason change must report change")
	}
	if reason, ok := store.Reason(key); !ok || reason != "model_not_found" {
		t.Fatalf("Reason = %q,%v", reason, ok)
	}
	store.Clear(key)
	if _, ok := store.Reason(key); ok {
		t.Fatal("clear left reason")
	}
}

func TestRedisQuotaStoreCountsAndRollsWindow(t *testing.T) {
	client := testClient(t)
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	store := NewRedisQuotaStore(client, func() time.Time { return now })
	tenant := t.Name() + "-" + time.Now().Format("150405.000000000")
	window := time.Hour
	if got := store.Used(tenant, "cred-a", window); got != 0 {
		t.Fatalf("initial used = %v", got)
	}
	store.Add(tenant, "cred-a", window, 40)
	store.Add(tenant, "cred-a", window, 60)
	store.Add(tenant, "cred-b", window, 5)
	if got := store.Used(tenant, "cred-a", window); got != 100 {
		t.Fatalf("cred-a used = %v, want 100", got)
	}
	if got := store.Used(tenant, "cred-b", window); got != 5 {
		t.Fatalf("cred-b used = %v, want 5", got)
	}
	now = now.Add(time.Hour)
	if got := store.Used(tenant, "cred-a", window); got != 0 {
		t.Fatalf("rolled window used = %v, want 0", got)
	}
	store.Add(tenant, "cred-a", window, 15)
	if got := store.Used(tenant, "cred-a", window); got != 15 {
		t.Fatalf("new window used = %v, want 15", got)
	}
}

func TestRedisUnavailableStoreReasonsBatchesReads(t *testing.T) {
	client := testClient(t)
	store := NewRedisUnavailableStore(client, time.Minute)
	suffix := time.Now().Format("150405.000000000")
	keyA := "batch-a-" + suffix
	keyB := "batch-b-" + suffix
	keyMissing := "batch-missing-" + suffix
	t.Cleanup(func() {
		_ = client.Del(context.Background(),
			"liteaig:routing:unavailable:"+encodedKey(keyA),
			"liteaig:routing:unavailable:"+encodedKey(keyB),
		).Err()
	})
	store.Mark(keyA, "no_channel")
	store.Mark(keyB, "model_not_found")
	reasons := store.Reasons([]string{keyA, keyB, keyMissing})
	if reasons[keyA] != "no_channel" || reasons[keyB] != "model_not_found" {
		t.Fatalf("reasons = %+v", reasons)
	}
	if _, ok := reasons[keyMissing]; ok {
		t.Fatalf("missing key included: %+v", reasons)
	}
}

func TestRedisQuotaStoreUsedMany(t *testing.T) {
	client := testClient(t)
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	store := NewRedisQuotaStore(client, func() time.Time { return now })
	tenant := t.Name() + "-" + time.Now().Format("150405.000000000")
	window := time.Hour
	store.Add(tenant, "cred-a", window, 40)
	store.Add(tenant, "cred-b", window, 7)
	used := store.UsedMany(tenant, []credentialpool.QuotaKey{
		{CredentialID: "cred-a", Window: window},
		{CredentialID: "cred-b", Window: window},
		{CredentialID: "missing", Window: window},
	})
	if used[credentialpool.QuotaKey{CredentialID: "cred-a", Window: window}] != 40 ||
		used[credentialpool.QuotaKey{CredentialID: "cred-b", Window: window}] != 7 {
		t.Fatalf("used = %+v", used)
	}
	if value, ok := used[credentialpool.QuotaKey{CredentialID: "missing", Window: window}]; !ok || value != 0 {
		t.Fatalf("missing key = %v,%v", value, ok)
	}
}
