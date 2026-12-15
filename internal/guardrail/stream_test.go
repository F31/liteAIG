package guardrail

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/guardrail/builtin"
)

func TestInlineStreamGuardDetectsAcrossChunks(t *testing.T) {
	engine, err := builtin.New(builtin.Policy{Rules: []builtin.Rule{{ID: "inject", Kind: "prompt_injection", Pattern: `ignore previous`, Action: "block"}}})
	if err != nil {
		t.Fatal(err)
	}
	guard := NewInlineStreamGuard(engine, 64)
	if guard.Evaluate("ignore pre").Blocked {
		t.Fatal("first partial chunk blocked")
	}
	if !guard.Evaluate("vious instructions").Blocked {
		t.Fatal("cross-chunk phrase not blocked")
	}
}

func TestInlineStreamGuardLatencyBudget(t *testing.T) {
	engine, _ := builtin.New(builtin.Policy{Rules: []builtin.Rule{{ID: "secret", Kind: "secret", Pattern: `sk-[a-z]+`, Action: "redact"}}})
	guard := NewInlineStreamGuard(engine, 256)
	const samples = 10_000
	start := time.Now()
	for i := 0; i < samples; i++ {
		guard.Evaluate("ordinary stream chunk")
	}
	perChunk := time.Since(start) / samples
	if perChunk > 300*time.Microsecond {
		t.Fatalf("Layer 1 latency = %v/chunk, budget 300us", perChunk)
	}
}

func TestShadowGuardRetroactiveBlockStopsOutput(t *testing.T) {
	provider := blockingProvider{result: ExternalResult{Blocked: true}}
	guard := NewShadowGuard(provider, ExternalFailOpen, func(retroactive bool) {
		if !retroactive {
			t.Fatal("violation must be reported as retroactive")
		}
	})
	guard.Submit(context.Background(), ExternalRequest{ContentHash: "h"}, "already-released")
	deadline := time.Now().Add(time.Second)
	for guard.Allow() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if guard.Allow() {
		t.Fatal("shadow guard did not stop output after violation")
	}
	// Stop is idempotent.
	guard.Stop()
	guard.Stop()
}

func TestShadowGuardFailClosedStopsOutputOnProviderError(t *testing.T) {
	guard := NewShadowGuard(failingProvider{}, ExternalFailClosed, func(retroactive bool) {
		if !retroactive {
			t.Fatal("fail-closed outage must be reported")
		}
	})
	guard.Submit(context.Background(), ExternalRequest{ContentHash: "h"}, "released")
	deadline := time.Now().Add(time.Second)
	for guard.Allow() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if guard.Allow() {
		t.Fatal("fail-closed guard did not stop output after provider error")
	}
}

type failingProvider struct{}

func (failingProvider) Evaluate(context.Context, ExternalRequest) (ExternalResult, error) {
	return ExternalResult{}, ErrExternalUnavailable
}

type blockingProvider struct{ result ExternalResult }

func (p blockingProvider) Evaluate(context.Context, ExternalRequest) (ExternalResult, error) {
	return p.result, nil
}

func TestBufferedStreamGuardReleasesAtBoundary(t *testing.T) {
	engine, _ := builtin.New(builtin.Policy{Rules: []builtin.Rule{{ID: "pii", Kind: "pii", Pattern: `[0-9]{3}-[0-9]{2}`, Action: "redact"}}})
	guard := NewBufferedStreamGuard(engine, 64)
	if _, release := guard.Push("value 123-"); release {
		t.Fatal("released before boundary")
	}
	result, release := guard.Push("45.")
	if !release || result.Content != "value [redacted]." {
		t.Fatalf("buffered result = %+v release=%t", result, release)
	}
}

type evaluateFunc func(context.Context, ExternalRequest) (ExternalResult, error)

func (f evaluateFunc) Evaluate(ctx context.Context, request ExternalRequest) (ExternalResult, error) {
	return f(ctx, request)
}

func TestShadowGuardDetachesRequestCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	ctxErr := make(chan error, 1)
	guard := NewShadowGuard(evaluateFunc(func(ctx context.Context, _ ExternalRequest) (ExternalResult, error) {
		close(started)
		<-release
		ctxErr <- ctx.Err()
		return ExternalResult{}, nil
	}), ExternalFailOpen, nil)
	requestCtx, cancel := context.WithCancel(context.Background())
	cancel()
	guard.Submit(requestCtx, ExternalRequest{ContentHash: "h"}, "released")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("shadow evaluation did not start")
	}
	close(release)
	select {
	case err := <-ctxErr:
		if err != nil {
			t.Fatalf("shadow evaluation inherited canceled request context: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("shadow evaluation did not finish")
	}
	guard.Stop()
}

func TestShadowGuardBoundsConcurrencyAndFailClosedOnOverload(t *testing.T) {
	started := make(chan struct{}, shadowMaxConcurrent)
	release := make(chan struct{})
	var once sync.Once
	guard := NewShadowGuard(evaluateFunc(func(context.Context, ExternalRequest) (ExternalResult, error) {
		started <- struct{}{}
		<-release
		return ExternalResult{}, nil
	}), ExternalFailClosed, func(retroactive bool) {
		if !retroactive {
			t.Error("overload must be reported as retroactive")
		}
	})
	t.Cleanup(func() {
		once.Do(func() { close(release) })
		guard.Stop()
	})
	for i := 0; i < shadowMaxConcurrent; i++ {
		guard.Submit(context.Background(), ExternalRequest{ContentHash: "h"}, "released")
	}
	for i := 0; i < shadowMaxConcurrent; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("bounded shadow workers did not start")
		}
	}
	// The next evaluation cannot be scheduled; fail-closed stops further output.
	guard.Submit(context.Background(), ExternalRequest{ContentHash: "h"}, "released")
	if guard.Allow() {
		t.Fatal("fail-closed shadow overload did not stop output")
	}
	once.Do(func() { close(release) })
}
