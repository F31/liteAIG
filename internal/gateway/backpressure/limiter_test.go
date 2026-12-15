package backpressure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLimiterBoundsConcurrencyAndQueues(t *testing.T) {
	limiter, err := New(Config{MaxConcurrent: 1, MaxQueue: 1, QueueTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// One waiter can queue.
	queuedResult := make(chan error, 1)
	go func() {
		releaseQueued, err := limiter.Acquire(context.Background())
		if err == nil {
			releaseQueued()
		}
		queuedResult <- err
	}()
	deadline := time.Now().Add(time.Second)
	for limiter.Stats().Queued != 1 {
		if time.Now().After(deadline) {
			t.Fatal("request did not enter queue")
		}
		time.Sleep(time.Millisecond)
	}
	// Queue is now full, so a third caller is rejected immediately.
	if _, err := limiter.Acquire(context.Background()); !errors.Is(err, ErrOverloaded) {
		t.Fatalf("third acquire err = %v, want ErrOverloaded", err)
	}
	release()
	if err := <-queuedResult; err != nil {
		t.Fatalf("queued acquire err = %v", err)
	}
	if stats := limiter.Stats(); stats.Active != 0 || stats.Queued != 0 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestLimiterQueueTimeoutAndContextCancel(t *testing.T) {
	limiter, err := New(Config{MaxConcurrent: 1, MaxQueue: 1, QueueTimeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limiter.Acquire(context.Background()); !errors.Is(err, ErrQueueTimeout) {
		t.Fatalf("timeout err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := limiter.Acquire(ctx)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for limiter.Stats().Queued != 1 {
		if time.Now().After(deadline) {
			t.Fatal("request did not enter queue")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v", err)
	}
	release()
	if stats := limiter.Stats(); stats.Active != 0 || stats.Queued != 0 {
		t.Fatalf("stats after cancel = %+v", stats)
	}
}

func TestLimiterMiddlewareRejectsOverloadWithRetryAfter(t *testing.T) {
	limiter, err := New(Config{MaxConcurrent: 1, MaxQueue: 0})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	unblock := make(chan struct{})
	var startedOnce sync.Once
	handler := limiter.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		startedOnce.Do(func() { close(started) })
		<-unblock
		w.WriteHeader(http.StatusOK)
	}))
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		response, err := http.Get(server.URL)
		if err == nil {
			_ = response.Body.Close()
		}
	}()
	<-started
	response, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.StatusCode)
	}
	if response.Header.Get("Retry-After") != "1" {
		t.Fatalf("retry-after = %q", response.Header.Get("Retry-After"))
	}
	close(unblock)
	wg.Wait()
	// Slot must be released after the first handler completes.
	response, err = http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("post-release status = %d", response.StatusCode)
	}
}

func TestLimiterValidation(t *testing.T) {
	for _, cfg := range []Config{
		{MaxConcurrent: 0},
		{MaxConcurrent: -1},
		{MaxConcurrent: 1, MaxQueue: -1},
		{MaxConcurrent: 1, MaxQueue: 1, QueueTimeout: 0},
	} {
		if _, err := New(cfg); err == nil || !strings.Contains(err.Error(), "backpressure") {
			t.Fatalf("invalid config accepted: %+v (%v)", cfg, err)
		}
	}
}
