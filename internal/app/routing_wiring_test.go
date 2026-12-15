package app

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/resilience/circuit"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

// routeTestSnapshot has two deployments with a soft route policy.
func routeTestSnapshot() *runtime.TenantRuntimeSnapshot {
	return runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Status: "active", Version: 3,
		Projects:    []runtime.Project{{ID: "project", Status: "active"}},
		Providers:   []runtime.Provider{{ID: "provider", Status: "enabled"}},
		Credentials: []runtime.Credential{{ID: "credential", ProviderID: "provider", Status: "enabled"}},
		Deployments: []runtime.Deployment{
			{ID: "cheap", ProviderID: "provider", CredentialID: "credential", Status: "enabled", Capabilities: []string{"chat"}, ContextWindow: 1000},
			{ID: "fast", ProviderID: "provider", CredentialID: "credential", Status: "enabled", Capabilities: []string{"chat"}, ContextWindow: 1000},
		},
		RoutePolicies: []runtime.RoutePolicy{{ID: "route", ProjectID: "project", Strategy: "soft", DeploymentIDs: []string{"cheap", "fast"}, ScoreWeights: map[string]float64{"cost": 1, "latency": 0, "load": 0, "cache": 0}, Version: 2}},
		LogicalModels: []runtime.LogicalModel{{ID: "logical", Alias: "default-chat", RoutePolicyID: "route"}},
	})
}

// TestRouteHealthTracksCircuitState verifies the routing health map marks a
// deployment with an open circuit unhealthy, feeding the planner's unhealthy
// exclusion.
func TestRouteHealthTracksCircuitState(t *testing.T) {
	snapshot := routeTestSnapshot()
	breaker := circuit.New(circuit.DefaultConfig(), systemClock{})
	p := &litePipeline{circuit: breaker, clock: systemClock{}, metrics: newRoutingMetrics(systemClock{})}
	for i := 0; i < circuit.DefaultConfig().MinSamples; i++ {
		breaker.Record("fast", "credential", false)
	}

	health := p.routeHealth(snapshot)
	if !health["cheap"] {
		t.Fatal("cheap must stay healthy")
	}
	if health["fast"] {
		t.Fatal("fast with open circuit must be unhealthy")
	}

	// The planner must exclude the unhealthy deployment.
	plan, err := (&routing.Planner{}).Plan(routing.Input{
		Snapshot: snapshot, LogicalModel: "default-chat", ProjectID: "project",
		RequestID: "r1", RequiredCapabilities: []string{"chat"},
		Health:  health,
		Metrics: map[string]routing.DeploymentMetrics{"cheap": {Cost: 0.01}, "fast": {Cost: 0.0001}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Selected() != "cheap" {
		t.Fatalf("selected %q, want cheap (fast unhealthy)", plan.Selected())
	}
	for _, evidence := range plan.Evidence() {
		if evidence.DeploymentID == "fast" && evidence.Eligible {
			t.Fatal("fast must be excluded as unhealthy")
		}
	}
}

// TestRoutingMetricsFeedBackIntoPlan verifies observations from one request
// change the next routing decision: the soft strategy picks the cheaper
// deployment once real cost data is recorded.
func TestRoutingMetricsFeedBackIntoPlan(t *testing.T) {
	snapshot := routeTestSnapshot()
	p := &litePipeline{metrics: newRoutingMetrics(systemClock{}), clock: systemClock{}}

	// Feed cost observations: cheap is cheaper, fast is pricier.
	p.metrics.observe("tenant", "cheap", 100, 0.01, 0, true)
	p.metrics.observe("tenant", "fast", 10, 0.50, 0, true)

	metrics := p.metrics.snapshot("tenant", p.clock.Now())
	plan, err := (&routing.Planner{}).Plan(routing.Input{
		Snapshot: snapshot, LogicalModel: "default-chat", ProjectID: "project",
		RequestID: "r1", RequiredCapabilities: []string{"chat"},
		Metrics: metrics,
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Selected() != "cheap" {
		t.Fatalf("soft strategy selected %q, want cheap (cost-weighted)", plan.Selected())
	}
	want := []string{"cheap", "fast"}
	if !reflect.DeepEqual(plan.Fallback(), want) {
		t.Fatalf("soft order = %v, want %v", plan.Fallback(), want)
	}
}

func TestConversationAffinitySticksAcrossTurns(t *testing.T) {
	clock := systemClock{}
	p := &litePipeline{
		planner:  &routing.Planner{},
		metrics:  newRoutingMetrics(clock),
		clock:    clock,
		affinity: routing.NewAffinityCache(time.Minute, clock.Now),
	}
	p.metrics.observe("tenant", "cheap", 100, 0.10, 0, true)
	p.metrics.observe("tenant", "fast", 10, 0.01, 0, true)
	newRequest := func(session string) *kernel.RequestContext {
		return &kernel.RequestContext{
			Request:     &interaction.UnifiedRequest{Model: "default-chat"},
			Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project", SessionID: session},
			Snapshot:    routeTestSnapshot(),
		}
	}
	first := newRequest("session-a")
	plan, err := p.planRoute(context.Background(), first)
	if err != nil || plan.Selected() != "fast" {
		t.Fatalf("baseline selected %q, %v (want fast)", plan.Selected(), err)
	}
	// An earlier turn of this conversation succeeded on cheap; despite fast
	// now scoring lower, the same session keeps its cached deployment.
	p.affinity.Record(conversationAffinityKey(first), "cheap")
	plan, err = p.planRoute(context.Background(), first)
	if err != nil || plan.Selected() != "cheap" {
		t.Fatalf("sticky selected %q, %v (want cheap)", plan.Selected(), err)
	}
	// Another conversation is unaffected.
	other := newRequest("session-b")
	plan, err = p.planRoute(context.Background(), other)
	if err != nil || plan.Selected() != "fast" {
		t.Fatalf("other session selected %q, %v (want fast)", plan.Selected(), err)
	}
}

// TestSimulatorMatchesProductionWithHealthAndMetrics verifies the routing
// simulator returns the same decision as production when both are fed the same
// live health and metrics inputs (simulator/production parity with Stage 10
// wiring).
func TestSimulatorMatchesProductionWithHealthAndMetrics(t *testing.T) {
	snapshot := routeTestSnapshot()
	planner := &routing.Planner{}
	simulator := routing.NewSimulator(planner)
	input := routing.Input{
		Snapshot: snapshot, LogicalModel: "default-chat", ProjectID: "project",
		RequestID: "r2", RequiredCapabilities: []string{"chat"},
		Health:  map[string]bool{"cheap": true, "fast": false},
		Metrics: map[string]routing.DeploymentMetrics{"cheap": {Cost: 0.01}, "fast": {Cost: 0.0001}},
	}
	production, err := planner.Plan(input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := simulator.Replay(input)
	if err != nil {
		t.Fatal(err)
	}
	if production.Selected() != replay.Selected() || !reflect.DeepEqual(production.Fallback(), replay.Fallback()) {
		t.Fatalf("simulator divergence: %s vs %s", production.Selected(), replay.Selected())
	}
}

// TestRouteHealthProbesOffRequestPath verifies provider probes are served from
// cache and refreshed asynchronously: routeHealth never blocks, shared provider
// credentials trigger one refresh, and recent observations take precedence.
func TestRouteHealthProbesOffRequestPath(t *testing.T) {
	snapshot := routeTestSnapshot()
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	probe := func(ctx context.Context, _, _, _ string) (bool, string) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return false, "unreachable"
		case <-ctx.Done():
			return false, "timeout"
		}
	}
	clock := systemClock{}
	p := &litePipeline{
		clock:   clock,
		metrics: newRoutingMetrics(clock),
		probe:   newProviderHealthProbe(probe, clock.Now, time.Minute),
	}
	done := make(chan map[string]bool, 1)
	go func() { done <- p.routeHealth(snapshot) }()
	select {
	case health := <-done:
		if !health["cheap"] || !health["fast"] {
			t.Fatalf("cold cache should be optimistically healthy while probe runs: %+v", health)
		}
	case <-time.After(time.Second):
		t.Fatal("routeHealth blocked on provider probe")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("background probe did not start")
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		health := p.routeHealth(snapshot)
		if !health["cheap"] && !health["fast"] {
			if calls.Load() != 1 {
				t.Fatalf("probe called %d times, want one shared refresh", calls.Load())
			}
			// With observations present, the probe is bypassed and the window rules.
			p.metrics.observe("tenant", "cheap", 10, 0.01, 0, true)
			health = p.routeHealth(snapshot)
			if !health["cheap"] {
				t.Fatal("cheap with recent success must be healthy despite a failing probe")
			}
			if health["fast"] {
				t.Fatal("fast (cold, failing probe) must stay unhealthy")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("background probe result was not reflected in routing health")
}

type recordingHealthProbe struct {
	calls int
}

func (r *recordingHealthProbe) Healthy(runtime.Provider, runtime.Credential) bool {
	r.calls++
	return true
}

func TestWarmHealthProbesEnabledDeployments(t *testing.T) {
	probe := &recordingHealthProbe{}
	p := &litePipeline{probe: probe}
	p.warmHealth([]*runtime.TenantRuntimeSnapshot{routeTestSnapshot()})
	if probe.calls != 2 {
		t.Fatalf("warm probes = %d, want 2 enabled deployments", probe.calls)
	}
}
