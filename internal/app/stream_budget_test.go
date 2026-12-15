package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

func TestStreamBudgetEnforcesPerStreamAndGlobalLimits(t *testing.T) {
	budget := newStreamBudget(4, 6)
	var usedA, usedB int64
	if err := budget.acquire(&usedA, 3); err != nil {
		t.Fatal(err)
	}
	if err := budget.acquire(&usedA, 2); err == nil || !errors.As(err, new(*kernelerrors.Error)) {
		t.Fatalf("per-stream overrun err = %v", err)
	}
	if usedA != 3 {
		t.Fatalf("rejected reservation changed usedA = %d", usedA)
	}
	if err := budget.acquire(&usedB, 4); err == nil {
		t.Fatal("global overrun accepted")
	}
	if err := budget.acquire(&usedB, 3); err != nil {
		t.Fatalf("global headroom rejected: %v", err)
	}
	budget.release(usedA)
	var usedC int64
	if err := budget.acquire(&usedC, 3); err != nil {
		t.Fatalf("release did not restore global headroom: %v", err)
	}
	budget.release(usedB)
	budget.release(usedC)
	if budget.total.Load() != 0 {
		t.Fatalf("total after release = %d", budget.total.Load())
	}
}

func TestStreamCollectorRejectsOverLimitChunkAndReleasesBudget(t *testing.T) {
	budget := newStreamBudget(5, 10)
	collector := newStreamCollector(&captureWriter{}, nil, time.Time{})
	collector.budget = budget
	ctx := context.Background()
	if err := collector.WriteChunk(ctx, contracts.StreamChunk{Event: interaction.StreamEvent{Delta: "hello"}}); err != nil {
		t.Fatalf("within limit: %v", err)
	}
	err := collector.WriteChunk(ctx, contracts.StreamChunk{Event: interaction.StreamEvent{Delta: "!"}})
	var ke *kernelerrors.Error
	if !errors.As(err, &ke) || ke.Code != "STREAM_TOO_LARGE" {
		t.Fatalf("over-limit err = %v", err)
	}
	if budget.total.Load() != 5 {
		t.Fatalf("reserved total = %d, want 5", budget.total.Load())
	}
	collector.Close()
	collector.Close()
	if budget.total.Load() != 0 {
		t.Fatalf("total after Close = %d, want 0", budget.total.Load())
	}
}
