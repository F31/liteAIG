package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestWriteGuardrailMetrics(t *testing.T) {
	recordGuardrailRequest(false)
	recordGuardrailRequest(true)
	recordGuardrailMatch(false, "block")
	recordGuardrailMatch(true, "shadow:block")
	var output strings.Builder
	writeGuardrailMetrics(func(format string, args ...any) {
		_, _ = fmt.Fprintf(&output, format, args...)
	})
	text := output.String()
	for _, want := range []string{
		`liteaig_guardrail_requests_total{mode="enforce"}`,
		`liteaig_guardrail_requests_total{mode="shadow"}`,
		`liteaig_guardrail_matches_total{mode="enforce",action="block"}`,
		`liteaig_guardrail_matches_total{mode="shadow",action="block"}`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, text)
		}
	}
}

func TestWriteAdaptiveRoutingMetrics(t *testing.T) {
	metrics := newRoutingMetrics(systemClock{})
	metrics.begin("tenant", "deployment")
	metrics.observe("tenant", "deployment", 50, 0.02, 0.5, true)
	var output strings.Builder
	writeAdaptiveRoutingMetrics(func(format string, args ...any) {
		_, _ = fmt.Fprintf(&output, format, args...)
	}, metrics)
	text := output.String()
	for _, want := range []string{
		`liteaig_routing_deployment_p99_latency_ms{tenant_id="tenant",deployment_id="deployment"}`,
		`liteaig_routing_deployment_failure_ratio{tenant_id="tenant",deployment_id="deployment"}`,
		`liteaig_routing_deployment_inflight{tenant_id="tenant",deployment_id="deployment"}`,
		`# HELP liteaig_routing_deployment_p99_latency_ms`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, text)
		}
	}
}
