package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/platform/id"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

func TestUnavailableMemoryDeprioritizesFailedDeployment(t *testing.T) {
	snapshot := routeTestSnapshot()
	sink := &parameterEventSink{}
	pipeline := &litePipeline{
		planner:     &routing.Planner{},
		metrics:     newRoutingMetrics(systemClock{}),
		affinity:    routing.NewAffinityCache(0, systemClock{}.Now),
		unavailable: routing.NewUnavailableCache(0, systemClock{}.Now),
		clock:       systemClock{},
		events:      sink,
		ids:         id.NewGenerator(nil),
	}
	pipeline.metrics.observe("tenant", "cheap", 100, 0.10, 0, true)
	pipeline.metrics.observe("tenant", "fast", 10, 0.01, 0, true)
	request := &kernel.RequestContext{
		RequestID:   "r1",
		Snapshot:    snapshot,
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request:     &interaction.UnifiedRequest{Model: "default-chat"},
	}
	plan, err := pipeline.planRoute(context.Background(), request)
	if err != nil || plan.Selected() != "fast" {
		t.Fatalf("baseline plan selected %q, %v (want fast)", plan.Selected(), err)
	}
	pipeline.recordUnavailable(context.Background(), request, []execution.Attempt{{
		DeploymentID: "fast", Outcome: "upstream_http_error", Unavailable: true, UnavailableReason: "model_not_found",
	}})
	plan, err = pipeline.planRoute(context.Background(), request)
	if err != nil || plan.Selected() != "cheap" {
		t.Fatalf("after cooldown selected %q, %v (want cheap)", plan.Selected(), err)
	}
	if got := plan.Fallback(); !reflect.DeepEqual(got, []string{"cheap", "fast"}) {
		t.Fatalf("fallback order = %v", got)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != "deployment.unavailable" || sink.events[0].Attributes["reason"] != "model_not_found" {
		t.Fatalf("events = %+v", sink.events)
	}
}
