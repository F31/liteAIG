package app

import (
	"context"
	"errors"
	"testing"

	"github.com/F31/liteAIG/internal/gateway/backpressure"
	"github.com/F31/liteAIG/internal/kernel"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

func TestNewGatewayLimiterDefaultsAndValidation(t *testing.T) {
	limiter, err := newGatewayLimiter(LiteOptions{})
	if err != nil || limiter == nil {
		t.Fatalf("default limiter = %v, %v", limiter, err)
	}
	for _, options := range []LiteOptions{
		{Gateway: GatewayOptions{MaxConcurrent: -1}},
		{Gateway: GatewayOptions{MaxQueue: -1}},
		{Gateway: GatewayOptions{QueueTimeout: -1}},
	} {
		if _, err := newGatewayLimiter(options); err == nil {
			t.Fatalf("invalid options accepted: %+v", options)
		}
	}
	configured, err := newGatewayLimiter(LiteOptions{Gateway: GatewayOptions{MaxConcurrent: 8, MaxQueue: 4, QueueTimeout: 100}})
	if err != nil || configured == nil {
		t.Fatalf("configured limiter = %v, %v", configured, err)
	}
	bulkhead, err := newTenantBulkhead(LiteOptions{})
	if err != nil || bulkhead == nil {
		t.Fatalf("default tenant bulkhead = %v, %v", bulkhead, err)
	}
	for _, options := range []LiteOptions{
		{Gateway: GatewayOptions{TenantMaxConcurrent: -1}},
		{Gateway: GatewayOptions{TenantMaxQueue: -1}},
		{Gateway: GatewayOptions{TenantQueueTimeout: -1}},
	} {
		if _, err := newTenantBulkhead(options); err == nil {
			t.Fatalf("invalid tenant bulkhead options accepted: %+v", options)
		}
	}
}

type rejectingBulkhead struct {
	key string
	err error
}

func (b *rejectingBulkhead) Acquire(_ context.Context, key string) (func(), error) {
	b.key = key
	return nil, b.err
}

func TestPipelineAppliesTenantBulkheadKey(t *testing.T) {
	bulkhead := &rejectingBulkhead{err: backpressure.ErrOverloaded}
	pipeline := &litePipeline{bulkhead: bulkhead}
	request := &kernel.RequestContext{
		RequestID:   "r1",
		Snapshot:    runtime.NewTenantSnapshot(runtime.TenantSnapshotData{TenantID: "tenant"}),
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request:     &interaction.UnifiedRequest{Model: "default-chat"},
	}
	err := pipeline.Run(context.Background(), request)
	var kernelErr *kernelerrors.Error
	if !errors.As(err, &kernelErr) || kernelErr.Code != "GATEWAY_OVERLOADED" || !kernelErr.Retryable {
		t.Fatalf("bulkhead error = %v", err)
	}
	if bulkhead.key != "tenant\x00project\x00default-chat" {
		t.Fatalf("bulkhead key = %q", bulkhead.key)
	}
}
