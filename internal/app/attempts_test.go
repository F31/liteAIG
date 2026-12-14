package app

import (
	"testing"

	"github.com/F31/liteAIG/internal/gateway/execution"
)

func TestAttemptsFromResultCountsRetriesAndFallbacks(t *testing.T) {
	cases := []struct {
		name      string
		attempts  []execution.Attempt
		retries   int
		fallbacks int
	}{
		{name: "single success", attempts: []execution.Attempt{{DeploymentID: "a", Number: 1, Outcome: "success"}}},
		{name: "same deployment retry", attempts: []execution.Attempt{{DeploymentID: "a", Number: 1}, {DeploymentID: "a", Number: 2, Outcome: "success"}}, retries: 1},
		{name: "failover once", attempts: []execution.Attempt{{DeploymentID: "a", Number: 1}, {DeploymentID: "b", Number: 1, Outcome: "success"}}, fallbacks: 1},
		{name: "retry then failover then retry", attempts: []execution.Attempt{{DeploymentID: "a", Number: 1}, {DeploymentID: "a", Number: 2}, {DeploymentID: "b", Number: 1}, {DeploymentID: "b", Number: 2}, {DeploymentID: "c", Number: 1, Outcome: "success"}}, retries: 2, fallbacks: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, retries, fallbacks := attemptsFromResult(&execution.Result{Attempts: tc.attempts})
			if retries != tc.retries || fallbacks != tc.fallbacks {
				t.Fatalf("retries=%d fallbacks=%d, want %d/%d", retries, fallbacks, tc.retries, tc.fallbacks)
			}
		})
	}
}
