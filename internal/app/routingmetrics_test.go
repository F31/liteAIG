package app

import (
	"fmt"
	"testing"
	"time"
)

func TestRoutingMetricsSnapshotAndHealth(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)

	metrics.begin("tenant", "dep-a")
	metrics.begin("tenant", "dep-a")
	metrics.observe("tenant", "dep-a", 120, 0.01, 0, true)
	metrics.observe("tenant", "dep-a", 80, 0.01, 0, true)

	snapshot := metrics.snapshot("tenant", now)
	depA, ok := snapshot["dep-a"]
	if !ok {
		t.Fatal("dep-a missing from snapshot")
	}
	// First observation seeds the EMA at 120, then the second blends 0.3*80 +
	// 0.7*120 = 108. Cost stays 0.01.
	if depA.LatencyMS != 108 || depA.Cost < 0.0099 || depA.Cost > 0.0101 {
		t.Fatalf("dep-a latency=%v cost=%v", depA.LatencyMS, depA.Cost)
	}
	if depA.Load != 0 {
		t.Fatalf("healthy dep-a load=%v want 0", depA.Load)
	}
	if !metrics.healthy("tenant", "dep-a", now) {
		t.Fatal("healthy dep-a reported unhealthy")
	}
}

func TestRoutingMetricsFailureRaisesLoadAndHealth(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)

	for i := 0; i < 4; i++ {
		metrics.begin("tenant", "dep-b")
		metrics.observe("tenant", "dep-b", 50, 0.02, 0, i%2 == 0) // 2 success, 2 failed
	}
	if !metrics.healthy("tenant", "dep-b", now) {
		t.Fatal("50% failure must stay healthy (below 50% threshold)")
	}
	for i := 0; i < 4; i++ {
		metrics.begin("tenant", "dep-b")
		metrics.observe("tenant", "dep-b", 50, 0.02, 0, false) // push past 50% failures
	}
	if metrics.healthy("tenant", "dep-b", now) {
		t.Fatal("majority-failure dep-b must be unhealthy")
	}
	snapshot := metrics.snapshot("tenant", now)
	if snapshot["dep-b"].Load <= 0 {
		t.Fatalf("failure dep-b load=%v want >0", snapshot["dep-b"].Load)
	}
}

func TestRoutingMetricsStaleWindowDropped(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)
	metrics.begin("tenant", "dep-c")
	metrics.observe("tenant", "dep-c", 10, 0.001, 0, true)

	if _, ok := metrics.snapshot("tenant", now)["dep-c"]; !ok {
		t.Fatal("fresh dep-c missing")
	}
	stale := now.Add(metricsWindow + time.Second)
	if _, ok := metrics.snapshot("tenant", stale)["dep-c"]; ok {
		t.Fatal("stale dep-c must be dropped from snapshot")
	}
	if !metrics.healthy("tenant", "dep-c", stale) {
		t.Fatal("stale (unknown) dep-c must be healthy")
	}
}

func TestRoutingMetricsCacheAffinityEWMA(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)

	// First request: 90 of 100 input tokens came from the provider cache.
	metrics.begin("tenant", "dep-cache")
	metrics.observe("tenant", "dep-cache", 50, 0.01, 0.9, true)
	// Second request: full cache hit (ratio 1.0): EWMA = 0.3*1.0 + 0.7*0.9.
	metrics.begin("tenant", "dep-cache")
	metrics.observe("tenant", "dep-cache", 50, 0.01, 1.0, true)

	snapshot := metrics.snapshot("tenant", now)
	affinity := snapshot["dep-cache"].CacheAffinity
	// seed 0.9 then blend 0.3*1.0 + 0.7*0.9 = 0.93
	if affinity < 0.92 || affinity > 0.94 {
		t.Fatalf("cache affinity EWMA = %v, want ~0.93", affinity)
	}

	// A deployment with no cache hits reports affinity 0 (not NaN/negative).
	metrics.begin("tenant", "dep-nocache")
	metrics.observe("tenant", "dep-nocache", 50, 0.01, 0, true)
	if affinity := metrics.snapshot("tenant", now)["dep-nocache"].CacheAffinity; affinity != 0 {
		t.Fatalf("no-cache affinity = %v, want 0", affinity)
	}
}

func TestRoutingMetricsUnknownHealthy(t *testing.T) {
	metrics := newRoutingMetrics(fixedClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)})
	if !metrics.healthy("tenant", "never-seen", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("never-observed deployment must be healthy")
	}
}

func TestRoutingMetricsTracksP99TailLatency(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	metrics := newRoutingMetrics(fixedClock{now: now})
	for i := 1; i <= 100; i++ {
		metrics.begin("tenant", "dep-tail")
		metrics.observe("tenant", "dep-tail", float64(i), 0.01, 0, true)
	}
	metric := metrics.snapshot("tenant", now)["dep-tail"]
	if metric.P99LatencyMS < 98 || metric.P99LatencyMS > 100 {
		t.Fatalf("p99 = %v, want ~99", metric.P99LatencyMS)
	}
}

func TestRoutingMetricsConsecutiveSuccessRecovery(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)
	for i := 0; i < 10; i++ {
		metrics.begin("tenant", "dep-recover")
		metrics.observe("tenant", "dep-recover", 20, 0.01, 0, false)
	}
	if metrics.healthy("tenant", "dep-recover", now) {
		t.Fatal("failure burst must be unhealthy")
	}
	for i := 0; i < metrics.recoverySamples; i++ {
		metrics.begin("tenant", "dep-recover")
		metrics.observe("tenant", "dep-recover", 20, 0.01, 0, true)
	}
	if !metrics.healthy("tenant", "dep-recover", now) {
		t.Fatal("sustained successes did not recover the verdict")
	}
	metrics.begin("tenant", "dep-recover")
	metrics.observe("tenant", "dep-recover", 20, 0.01, 0, false)
	if metrics.healthy("tenant", "dep-recover", now) {
		t.Fatal("a new failure must reset the recovery streak")
	}
}

func TestRoutingMetricsConfigurableHealthThresholds(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	metrics := newRoutingMetrics(clock)
	metrics.window = time.Minute
	metrics.failureThreshold = 0.8
	metrics.minSamples = 5
	for i := 0; i < 4; i++ {
		metrics.begin("tenant", "dep-config")
		metrics.observe("tenant", "dep-config", 20, 0.01, 0, false)
	}
	if !metrics.healthy("tenant", "dep-config", now) {
		t.Fatal("below configured min samples must stay healthy")
	}
	metrics.begin("tenant", "dep-config")
	metrics.observe("tenant", "dep-config", 20, 0.01, 0, false)
	if metrics.healthy("tenant", "dep-config", now) {
		t.Fatal("failure ratio above configured threshold must be unhealthy")
	}
}

func TestRoutingMetricsAreTenantScoped(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	metrics := newRoutingMetrics(fixedClock{now: now})
	metrics.begin("tenant-a", "deployment")
	metrics.observe("tenant-a", "deployment", 50, 0.01, 0, true)
	if _, ok := metrics.snapshot("tenant-b", now)["deployment"]; ok {
		t.Fatal("tenant-b observed tenant-a deployment metrics")
	}
	if !metrics.healthy("tenant-b", "deployment", now) {
		t.Fatal("tenant-b must have an independent unknown-healthy deployment")
	}
	if metrics.hasData("tenant-b", "deployment", now) {
		t.Fatal("tenant-b inherited tenant-a observation data")
	}
}

func TestRoutingMetricsExportIncludesAdaptiveWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	metrics := newRoutingMetrics(fixedClock{now: now})
	metrics.begin("tenant", "dep")
	metrics.observe("tenant", "dep", 50, 0.02, 0.5, true)
	metrics.begin("tenant", "dep")
	metrics.observe("tenant", "dep", 100, 0.03, 0.25, false)
	samples, _ := metrics.export(now)
	if len(samples) != 1 {
		t.Fatalf("export = %+v", samples)
	}
	sample := samples[0]
	if sample.TenantID != "tenant" || sample.DeploymentID != "dep" || sample.Success != 1 || sample.Failed != 1 || sample.P99LatencyMS == 0 {
		t.Fatalf("sample = %+v", sample)
	}
}

func TestRoutingMetricsExportRespectsCardinalityLimit(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	metrics := newRoutingMetrics(fixedClock{now: now})
	for i := 0; i <= routingMetricsExportLimit; i++ {
		id := fmt.Sprintf("deployment-%05d", i)
		metrics.begin("tenant", id)
		metrics.observe("tenant", id, 50, 0, 0, true)
	}
	samples, dropped := metrics.export(now)
	if len(samples) != routingMetricsExportLimit || dropped != 1 {
		t.Fatalf("export len=%d dropped=%d, want len=%d dropped=1", len(samples), dropped, routingMetricsExportLimit)
	}
}

func TestBuildRoutingMetricsExportLimit(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	metrics := buildRoutingMetrics(litePipelineOptions{Clock: fixedClock{now: now}, RoutingMetricsExportLimit: 2})
	for _, id := range []string{"dep-a", "dep-b", "dep-c"} {
		metrics.observe("tenant", id, 50, 0, 0, true)
	}
	samples, dropped := metrics.export(now)
	if len(samples) != 2 || dropped != 1 {
		t.Fatalf("export len=%d dropped=%d, want len=2 dropped=1", len(samples), dropped)
	}
}
