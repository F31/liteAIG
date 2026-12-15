package app

import (
	"context"
	"strings"
	"testing"
	"time"

	gatewayguardrail "github.com/F31/liteAIG/internal/gateway/guardrail"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

type captureWriter struct {
	deltas strings.Builder
	chunks []contracts.StreamChunk
}

func (w *captureWriter) WriteChunk(_ context.Context, chunk contracts.StreamChunk) error {
	w.deltas.WriteString(chunk.Event.Delta)
	w.chunks = append(w.chunks, chunk)
	return nil
}

func TestStreamCollectorRestoresMaskedPlaceholdersAcrossChunks(t *testing.T) {
	snapshot := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 1,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", Rules: []runtime.GuardrailRule{
			{ID: "email", Kind: "pii", Pattern: `[a-z]+@[a-z]+\.com`, Action: "mask"},
		}},
	})
	policy, err := gatewayguardrail.CompilePolicy(snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	masker := policy.NewMasker()
	if masker == nil {
		t.Fatal("NewMasker() returned nil")
	}
	const original = "mail alice@example.com now"
	masked, _ := masker.Mask(original)
	out := &captureWriter{}
	collector := newStreamCollector(out, nil, time.Time{})
	collector.restorer = gatewayguardrail.NewStreamRestorer(masker)
	for offset := 0; offset < len(masked); offset += 5 {
		end := offset + 5
		if end > len(masked) {
			end = len(masked)
		}
		if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{Delta: masked[offset:end]}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{Final: true}}); err != nil {
		t.Fatal(err)
	}
	if out.deltas.String() != original {
		t.Fatalf("delivered = %q, want %q", out.deltas.String(), original)
	}
	if got := collector.Response(time.Unix(1, 0)).Choices[0].Message.Content; got != original {
		t.Fatalf("assembled response = %q, want %q", got, original)
	}
}

func TestStreamCollectorRestoresMaskedToolCallArguments(t *testing.T) {
	snapshot := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 1,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", Rules: []runtime.GuardrailRule{
			{ID: "email", Kind: "pii", Pattern: `[a-z]+@[a-z]+\.com`, Action: "mask"},
		}},
	})
	policy, err := gatewayguardrail.CompilePolicy(snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	masker := policy.NewMasker()
	if masker == nil {
		t.Fatal("NewMasker() returned nil")
	}
	const original = `{"email":"alice@example.com"}`
	masked, _ := masker.Mask(original)
	out := &captureWriter{}
	collector := newStreamCollector(out, nil, time.Time{})
	collector.restorer = gatewayguardrail.NewStreamRestorer(masker)
	for offset := 0; offset < len(masked); offset += 4 {
		end := offset + 4
		if end > len(masked) {
			end = len(masked)
		}
		delta := interaction.ToolCallDelta{Index: 0, Arguments: masked[offset:end]}
		if offset == 0 {
			delta.ID = "call_1"
			delta.Type = "function"
			delta.Name = "lookup"
		}
		if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{ToolCallDeltas: []interaction.ToolCallDelta{delta}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{StopReason: "tool_calls", Final: true}}); err != nil {
		t.Fatal(err)
	}
	var arguments strings.Builder
	for _, chunk := range out.chunks {
		for _, delta := range chunk.Event.ToolCallDeltas {
			arguments.WriteString(delta.Arguments)
		}
	}
	if arguments.String() != original {
		t.Fatalf("restored arguments = %q, want %q", arguments.String(), original)
	}
	if strings.Contains(arguments.String(), "__LITEAIG_MASK_") {
		t.Fatal("mask placeholder leaked in streaming tool call")
	}
}

func TestStreamCollectorMergesSplitUsage(t *testing.T) {
	collector := newStreamCollector(nil, nil, time.Time{})
	startUsage := interaction.UnifiedUsage{InputTokens: 10, OutputTokens: 1, CacheReadTokens: 5, CacheWriteTokens: 2, Source: interaction.UsageProvider}
	if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{ID: "msg_1", Usage: &startUsage}}); err != nil {
		t.Fatal(err)
	}
	deltaUsage := interaction.UnifiedUsage{OutputTokens: 20, Source: interaction.UsageProvider}
	if err := collector.WriteChunk(context.Background(), contracts.StreamChunk{Event: interaction.StreamEvent{Delta: "hi", StopReason: "end_turn", Usage: &deltaUsage, Final: true}}); err != nil {
		t.Fatal(err)
	}
	usage := collector.Response(time.Unix(1, 0)).Usage
	if usage.InputTokens != 10 || usage.OutputTokens != 20 || usage.CacheReadTokens != 5 || usage.CacheWriteTokens != 2 {
		t.Fatalf("merged usage = %+v", usage)
	}
	if usage.TotalTokens() != 37 {
		t.Fatalf("total = %d, want 37", usage.TotalTokens())
	}
}
