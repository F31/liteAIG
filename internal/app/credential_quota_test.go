package app

import (
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/resilience/credentialpool"
)

type advanceClock struct{ now time.Time }

func (c *advanceClock) Now() time.Time { return c.now }

func quotaSnapshot() *runtime.TenantRuntimeSnapshot {
	return runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant", TenantRef: "ref", Version: 1,
		Projects:  []runtime.Project{{ID: "project", Status: "active"}},
		Providers: []runtime.Provider{{ID: "provider", Status: "enabled"}},
		Credentials: []runtime.Credential{
			{ID: "cred-a", ProviderID: "provider", Status: "enabled", QuotaTokens: 100, QuotaWindowSeconds: 3600},
			{ID: "cred-b", ProviderID: "provider", Status: "enabled", QuotaTokens: 100, QuotaWindowSeconds: 3600},
		},
		CredentialPools: []runtime.CredentialPool{{
			ID: "pool", ProviderID: "provider", Strategy: "quota_aware",
			Members: []runtime.PoolMember{{CredentialID: "cred-a"}, {CredentialID: "cred-b"}},
		}},
		Deployments: []runtime.Deployment{{ID: "dep", ProviderID: "provider", PoolID: "pool", Status: "enabled"}},
	})
}

func TestCredentialQuotaAwareSelectionAndWindows(t *testing.T) {
	clock := &advanceClock{now: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}
	pipeline := &litePipeline{quota: credentialpool.NewQuotaTracker(clock.Now), clock: clock}
	snapshot := quotaSnapshot()
	req := &kernel.RequestContext{
		Snapshot:    snapshot,
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request:     &interaction.UnifiedRequest{Model: "default-chat"},
	}
	deployment, ok := snapshot.Deployment("dep")
	if !ok {
		t.Fatal("deployment missing")
	}
	selectCredential := func() string {
		state := pipeline.credentialState(req, snapshot, deployment)
		pool, err := credentialpool.FromSnapshot(snapshot, deployment, state)
		if err != nil {
			t.Fatal(err)
		}
		selected, err := pool.Select("key")
		if err != nil {
			t.Fatal(err)
		}
		return selected
	}
	if first := selectCredential(); first != "cred-a" {
		t.Fatalf("initial selection = %q, want cred-a (id tie-break)", first)
	}
	pipeline.recordCredentialQuota(req, "cred-a", 90)
	if second := selectCredential(); second != "cred-b" {
		t.Fatalf("after usage selection = %q, want cred-b (more quota headroom)", second)
	}
	pipeline.recordCredentialQuota(req, "cred-b", 90)
	clock.now = clock.now.Add(time.Hour)
	if used := pipeline.quota.Used("tenant", "cred-a", time.Hour); used != 0 {
		t.Fatalf("rolled window used = %v, want 0", used)
	}
	if afterReset := selectCredential(); afterReset != "cred-a" {
		t.Fatalf("after rollover selection = %q, want cred-a", afterReset)
	}
}

func TestSuccessfulCredentialUsesLastSuccess(t *testing.T) {
	attempts := []execution.Attempt{
		{DeploymentID: "dep", CredentialID: "cred-a", Outcome: "upstream_http_error"},
		{DeploymentID: "dep", CredentialID: "cred-b", Outcome: "success"},
	}
	if got := successfulCredential(attempts); got != "cred-b" {
		t.Fatalf("successfulCredential = %q, want cred-b", got)
	}
}
