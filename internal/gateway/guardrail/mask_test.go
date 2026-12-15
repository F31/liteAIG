package guardrail

import (
	"context"
	"strings"
	"testing"

	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

func maskSnapshot() *runtime.TenantRuntimeSnapshot {
	return runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 1,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", Rules: []runtime.GuardrailRule{
			{ID: "email", Kind: "pii", Pattern: `[a-z]+@[a-z]+\.com`, Action: "mask"},
			{ID: "key", Kind: "secret", Pattern: `sk-[a-z0-9]+`, Action: "mask"},
		}},
	})
}

func maskerFor(t *testing.T, snapshot *runtime.TenantRuntimeSnapshot) (*Masker, error) {
	t.Helper()
	policy, err := CompilePolicy(snapshot, nil)
	if err != nil {
		return nil, err
	}
	return policy.NewMasker(), nil
}

func TestMaskerMasksAndRestoresStablePlaceholders(t *testing.T) {
	masker, err := maskerFor(t, maskSnapshot())
	if err != nil || masker == nil {
		t.Fatalf("maskerFor(t, )=%v,%v", masker, err)
	}
	original := "email alice@example.com key sk-abc123 end"
	masked, matches := masker.Mask(original)
	if strings.Contains(masked, "alice@example.com") || strings.Contains(masked, "sk-abc123") {
		t.Fatalf("sensitive value leaked in masked content: %q", masked)
	}
	if len(matches) != 2 || matches[0].Action != "mask" || matches[0].ContentHash == "" {
		t.Fatalf("matches = %+v", matches)
	}
	again, _ := masker.Mask(original)
	if again != masked {
		t.Fatalf("placeholders not stable:\n%s\n%s", masked, again)
	}
	if restored := masker.Restore(masked); restored != original {
		t.Fatalf("restored = %q, want %q", restored, original)
	}
	empty, err := maskerFor(t, nil)
	if err != nil || empty != nil {
		t.Fatalf("nil snapshot masker = %v,%v", empty, err)
	}
}

func TestStreamRestorerHandlesSplitPlaceholders(t *testing.T) {
	masker, err := maskerFor(t, maskSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	original := "mail alice@example.com now"
	masked, _ := masker.Mask(original)
	restorer := NewStreamRestorer(masker)
	var delivered strings.Builder
	for offset := 0; offset < len(masked); offset += 3 {
		end := offset + 3
		if end > len(masked) {
			end = len(masked)
		}
		delivered.WriteString(restorer.Write(masked[offset:end], false))
	}
	delivered.WriteString(restorer.Write("", true))
	if delivered.String() != original {
		t.Fatalf("delivered = %q, want %q", delivered.String(), original)
	}
	if strings.Contains(delivered.String(), maskPrefix) {
		t.Fatal("placeholder leaked to client stream")
	}
}

func TestStreamRestorerHandlesEverySplitBoundary(t *testing.T) {
	masker, err := maskerFor(t, maskSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	original := "mail alice@example.com now"
	masked, _ := masker.Mask(original)
	for split := 1; split < len(masked); split++ {
		restorer := NewStreamRestorer(masker)
		var delivered strings.Builder
		delivered.WriteString(restorer.Write(masked[:split], false))
		delivered.WriteString(restorer.Write(masked[split:], false))
		delivered.WriteString(restorer.Write("", true))
		if delivered.String() != original {
			t.Fatalf("split %d: delivered = %q, want %q", split, delivered.String(), original)
		}
		if strings.Contains(delivered.String(), maskPrefix) {
			t.Fatalf("split %d: placeholder leaked: %q", split, delivered.String())
		}
	}
}

func TestGuardrailMaskRoundTripThroughHandler(t *testing.T) {
	snapshot := maskSnapshot()
	policy, err := CompilePolicy(snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	masker := policy.NewMasker()
	sink := &sink{}
	request := &kernel.RequestContext{
		RequestID:   "r1",
		Snapshot:    snapshot,
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request: &interaction.UnifiedRequest{Chat: &interaction.ChatPayload{Messages: []interaction.Message{
			{Role: "user", Content: "contact alice@example.com"},
		}}},
	}
	input := Handler{Policy: policy, Masker: masker, Sink: sink, IDs: ids{}, Clock: clock{}}
	if _, err := input.Handle(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	masked := request.Request.Chat.Messages[0].Content
	if strings.Contains(masked, "alice@example.com") || !strings.HasPrefix(masked, "contact "+maskPrefix) {
		t.Fatalf("input was not masked: %q", masked)
	}
	if sink.event.Attributes["action"] != "mask" || sink.event.Attributes["rule_id"] != "email" {
		t.Fatalf("mask match event = %+v", sink.event)
	}
	request.Response = &interaction.UnifiedResponse{Choices: []interaction.Choice{{
		Message: interaction.Message{Role: "assistant", Content: "sure " + masked},
	}}}
	output := Handler{Policy: policy, Masker: masker, Output: true}
	if _, err := output.Handle(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if got := request.Response.Choices[0].Message.Content; got != "sure contact alice@example.com" {
		t.Fatalf("output not restored: %q", got)
	}
}

func TestCompiledGuardrailArtifactsReusedPerSnapshot(t *testing.T) {
	snapshot := maskSnapshot()
	firstPolicy, err := CompilePolicy(snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	secondPolicy, err := CompilePolicy(snapshot, nil)
	if err != nil || firstPolicy != secondPolicy {
		t.Fatalf("policy not reused: first=%p second=%p err=%v", firstPolicy, secondPolicy, err)
	}
	maskerOne := firstPolicy.NewMasker()
	maskerTwo := secondPolicy.NewMasker()
	if maskerOne.rules[0].regex != maskerTwo.rules[0].regex {
		t.Fatal("mask rule templates were recompiled per request")
	}
	// Distinct snapshot generations must not share compiled policies even when
	// tenant/version match.
	other := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 1,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", Rules: []runtime.GuardrailRule{
			{ID: "block", Kind: "keyword", Pattern: "nope", Action: "block"},
		}},
	})
	otherPolicy, err := CompilePolicy(other, nil)
	if err != nil {
		t.Fatal(err)
	}
	if otherPolicy.Engine() == firstPolicy.Engine() || !otherPolicy.Engine().Evaluate("nope").Blocked {
		t.Fatal("snapshot generations shared a stale compiled engine")
	}
}
