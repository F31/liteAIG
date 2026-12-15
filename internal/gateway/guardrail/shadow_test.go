package guardrail

import (
	"context"
	"testing"

	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

func shadowSnapshot(rules []runtime.GuardrailRule) *runtime.TenantRuntimeSnapshot {
	return runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 9,
		Guardrail: runtime.GuardrailPolicy{Mode: "shadow", Rules: rules},
	})
}

func TestShadowPolicyObservesButDoesNotAlterInput(t *testing.T) {
	policy, err := CompilePolicy(shadowSnapshot([]runtime.GuardrailRule{
		{ID: "blocked", Kind: "keyword", Pattern: "forbidden", Action: "block"},
		{ID: "email", Kind: "regex", Pattern: `[a-z]+@[a-z]+\.com`, Action: "mask"},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	sink := &sink{}
	var observedShadow bool
	var observedAction string
	handler := Handler{Policy: policy, Masker: policy.NewMasker(), Sink: sink, IDs: ids{}, Clock: clock{}, OnMatch: func(shadow bool, action string) {
		observedShadow, observedAction = shadow, action
	}}
	request := &kernel.RequestContext{
		RequestID: "r", Snapshot: shadowSnapshot(nil),
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request:     &interaction.UnifiedRequest{Chat: &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: "forbidden alice@example.com"}}}},
	}
	if _, err := handler.Handle(context.Background(), request); err != nil {
		t.Fatalf("shadow input must not block: %v", err)
	}
	if got := request.Request.Chat.Messages[0].Content; got != "forbidden alice@example.com" {
		t.Fatalf("shadow mode altered input: %q", got)
	}
	if sink.event.Attributes["action"] == "" || sink.event.Attributes["action"] == "block" || sink.event.Attributes["action"] == "mask" {
		t.Fatalf("shadow match event action = %q", sink.event.Attributes["action"])
	}
	if !observedShadow || (observedAction != "block" && observedAction != "mask") {
		t.Fatalf("observer = shadow:%v action:%q", observedShadow, observedAction)
	}
}

func TestShadowPolicyDoesNotBlockOutputToolArguments(t *testing.T) {
	policy, err := CompilePolicy(shadowSnapshot([]runtime.GuardrailRule{
		{ID: "ssn", Kind: "pii", Pattern: `[0-9]{3}-[0-9]{2}-[0-9]{4}`, Action: "block"},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	store := &securityStore{}
	handler := Handler{Policy: policy, Output: true, SecurityEvents: store, IDs: ids{}, Clock: clock{}}
	request := &kernel.RequestContext{
		RequestID: "r", Snapshot: shadowSnapshot(nil),
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Response: &interaction.UnifiedResponse{Choices: []interaction.Choice{{Message: interaction.Message{
			Role: "assistant", ToolCalls: []interaction.ToolCall{{ID: "call", Function: interaction.ToolCallFunction{Name: "pay", Arguments: `{"ssn":"123-45-6789"}`}}},
		}}}},
	}
	if _, err := handler.Handle(context.Background(), request); err != nil {
		t.Fatalf("shadow output must not block: %v", err)
	}
	if got := request.Response.Choices[0].Message.ToolCalls[0].Function.Arguments; got != `{"ssn":"123-45-6789"}` {
		t.Fatalf("shadow output altered arguments: %s", got)
	}
	if len(store.events) != 1 || store.events[0].Action != "shadow:block" {
		t.Fatalf("shadow events = %+v", store.events)
	}
}

func TestShadowPercentSelectsCanarySlice(t *testing.T) {
	rules := []runtime.GuardrailRule{{ID: "blocked", Kind: "keyword", Pattern: "forbidden", Action: "block"}}
	enforcing := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 10,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", ShadowPercent: 100, Rules: rules},
	})
	policy, err := CompilePolicy(enforcing, nil)
	if err != nil {
		t.Fatal(err)
	}
	shadowed := policy.ShadowFor("tenant\x00project")
	if !shadowed.Shadow() {
		t.Fatal("100% canary did not select shadow")
	}
	request := &kernel.RequestContext{
		RequestID: "r", Snapshot: enforcing,
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request:     &interaction.UnifiedRequest{Chat: &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: "forbidden"}}}},
	}
	if _, err := (Handler{Policy: shadowed}).Handle(context.Background(), request); err != nil {
		t.Fatalf("canary shadow blocked: %v", err)
	}
	if request.Request.Chat.Messages[0].Content != "forbidden" {
		t.Fatal("canary shadow altered content")
	}
	enforcingPolicy := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 11,
		Guardrail: runtime.GuardrailPolicy{Mode: "enforce", Rules: rules},
	})
	normal, err := CompilePolicy(enforcingPolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normal.ShadowFor("tenant\x00project").Shadow() {
		t.Fatal("0% canary selected shadow")
	}
}
