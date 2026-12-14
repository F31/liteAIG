package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/platform/id"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

type parameterEventSink struct{ events []contracts.DomainEvent }

func (s *parameterEventSink) Emit(_ context.Context, event contracts.DomainEvent) error {
	s.events = append(s.events, event)
	return nil
}

func parameterSnapshot(mode string) *runtime.TenantRuntimeSnapshot {
	return runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 1,
		Projects:      []runtime.Project{{ID: "project", Status: "active"}},
		Providers:     []runtime.Provider{{ID: "provider", Type: "anthropic", Status: "enabled", ParameterMode: mode}},
		Credentials:   []runtime.Credential{{ID: "cred", ProviderID: "provider", Status: "enabled"}},
		Deployments:   []runtime.Deployment{{ID: "dep", ProviderID: "provider", CredentialID: "cred", Status: "enabled"}},
		RoutePolicies: []runtime.RoutePolicy{{ID: "route", ProjectID: "project", Strategy: "priority", DeploymentIDs: []string{"dep"}}},
		LogicalModels: []runtime.LogicalModel{{ID: "logical", Alias: "default-chat", RoutePolicyID: "route"}},
	})
}

func parameterRequest(snapshot *runtime.TenantRuntimeSnapshot) *kernel.RequestContext {
	return &kernel.RequestContext{
		RequestID:   "req-1",
		Snapshot:    snapshot,
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request: &interaction.UnifiedRequest{
			Model: "default-chat",
			Chat: &interaction.ChatPayload{
				Messages:       []interaction.Message{{Role: "user", Content: "hi"}},
				Stop:           []string{"END"},
				ResponseFormat: json.RawMessage(`{"type":"json_object"}`),
			},
			Parameters: map[string]json.RawMessage{
				"seed":  json.RawMessage("42"),
				"top_k": json.RawMessage("5"),
			},
		},
	}
}

func planForParameterTest(t *testing.T, snapshot *runtime.TenantRuntimeSnapshot) *routing.RoutePlan {
	t.Helper()
	plan, err := (&routing.Planner{}).Plan(routing.Input{Snapshot: snapshot, LogicalModel: "default-chat", ProjectID: "project", RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestApplyParameterCompatibilityPermissiveDropsWithWarningEvent(t *testing.T) {
	snapshot := parameterSnapshot("permissive")
	request := parameterRequest(snapshot)
	sink := &parameterEventSink{}
	pipeline := &litePipeline{events: sink, ids: id.NewGenerator(nil), clock: systemClock{}}
	if err := pipeline.applyParameterCompatibility(context.Background(), request, planForParameterTest(t, snapshot)); err != nil {
		t.Fatal(err)
	}
	if _, ok := request.Request.Parameters["seed"]; ok {
		t.Fatalf("seed leaked to Anthropic wire: %+v", request.Request.Parameters)
	}
	if string(request.Request.Parameters["top_k"]) != "5" {
		t.Fatalf("valid parameter dropped: %+v", request.Request.Parameters)
	}
	if len(request.Request.Chat.ResponseFormat) != 0 || len(request.Request.Chat.Stop) != 1 {
		t.Fatalf("chat fields = %+v", request.Request.Chat)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != "parameter.compatibility" {
		t.Fatalf("events = %+v", sink.events)
	}
}

func TestApplyParameterCompatibilityStrictRejects(t *testing.T) {
	snapshot := parameterSnapshot("strict")
	request := parameterRequest(snapshot)
	pipeline := &litePipeline{clock: systemClock{}}
	err := pipeline.applyParameterCompatibility(context.Background(), request, planForParameterTest(t, snapshot))
	var kernelErr *kernelerrors.Error
	if !errors.As(err, &kernelErr) || kernelErr.Code != "UNSUPPORTED_PARAMETER" {
		t.Fatalf("strict error = %v", err)
	}
}
