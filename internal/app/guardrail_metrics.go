package app

import (
	"strings"
	"sync"
)

type guardrailMetricKey struct {
	mode   string
	action string
}

var guardrailMetrics = struct {
	sync.Mutex
	requests map[string]uint64
	matches  map[guardrailMetricKey]uint64
}{
	requests: map[string]uint64{},
	matches:  map[guardrailMetricKey]uint64{},
}

func recordGuardrailRequest(shadow bool) {
	mode := "enforce"
	if shadow {
		mode = "shadow"
	}
	guardrailMetrics.Lock()
	guardrailMetrics.requests[mode]++
	guardrailMetrics.Unlock()
}

func recordGuardrailMatch(shadow bool, action string) {
	mode := "enforce"
	if shadow {
		mode = "shadow"
	}
	action = strings.TrimPrefix(strings.TrimSpace(action), "shadow:")
	if action == "" {
		action = "unknown"
	}
	key := guardrailMetricKey{mode: mode, action: action}
	guardrailMetrics.Lock()
	guardrailMetrics.matches[key]++
	guardrailMetrics.Unlock()
}

func writeGuardrailMetrics(write func(string, ...any)) {
	guardrailMetrics.Lock()
	requests := make(map[string]uint64, len(guardrailMetrics.requests))
	for key, value := range guardrailMetrics.requests {
		requests[key] = value
	}
	matches := make(map[guardrailMetricKey]uint64, len(guardrailMetrics.matches))
	for key, value := range guardrailMetrics.matches {
		matches[key] = value
	}
	guardrailMetrics.Unlock()
	if len(requests) == 0 && len(matches) == 0 {
		return
	}
	write("# HELP liteaig_guardrail_requests_total Requests evaluated by guardrail mode.\n")
	write("# TYPE liteaig_guardrail_requests_total counter\n")
	for _, mode := range []string{"enforce", "shadow"} {
		write("liteaig_guardrail_requests_total{mode=%q} %d\n", mode, requests[mode])
	}
	write("# HELP liteaig_guardrail_matches_total Guardrail rule matches by enforcement mode and action.\n")
	write("# TYPE liteaig_guardrail_matches_total counter\n")
	for key, value := range matches {
		write("liteaig_guardrail_matches_total{mode=%q,action=%q} %d\n", key.mode, key.action, value)
	}
}
