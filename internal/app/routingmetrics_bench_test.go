package app

import (
	"testing"
	"time"
)

func benchmarkRoutingMetrics() *routingMetrics {
	metrics := newRoutingMetrics(systemClock{})
	for i := 0; i < 64; i++ {
		tenant := "tenant"
		deployment := "deployment-" + string(rune('a'+i%26))
		metrics.begin(tenant, deployment)
		metrics.observe(tenant, deployment, float64(20+i), 0.001*float64(i), 0.5, true)
	}
	return metrics
}

func BenchmarkRoutingMetricsSnapshot(b *testing.B) {
	metrics := benchmarkRoutingMetrics()
	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = metrics.snapshot("tenant", now)
	}
}

func BenchmarkRoutingMetricsExport(b *testing.B) {
	metrics := benchmarkRoutingMetrics()
	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = metrics.export(now)
	}
}
