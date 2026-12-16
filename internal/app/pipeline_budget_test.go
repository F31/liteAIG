package app

import (
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/identity"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

func TestBudgetPolicyMatchesTrustedUserAndOrg(t *testing.T) {
	snapshot := runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant",
		BudgetPolicies: []runtime.BudgetPolicy{
			{ID: "tenant-wide", TenantID: "tenant", WindowHours: 1, TokenLimit: 100, Mode: "hard"},
			{ID: "user", TenantID: "tenant", UserID: "user-1", WindowHours: 1, TokenLimit: 20, Mode: "hard"},
			{ID: "org", TenantID: "tenant", OrgUnitID: "org-1", WindowHours: 1, TokenLimit: 30, Mode: "hard"},
		},
	})
	request := &kernel.RequestContext{Snapshot: snapshot, AttributionTrust: identity.AttributionVerified, UserID: "user-1", OrgUnitID: "org-1", Interaction: &interaction.Context{TenantID: "tenant"}}
	policy, ok := budgetPolicyFor(request, time.Now())
	if !ok || policy.ID != "org" {
		t.Fatalf("policy=%+v ok=%v", policy, ok)
	}
	request.AttributionTrust = identity.AttributionKeyBound
	policy, ok = budgetPolicyFor(request, time.Now())
	if !ok || policy.ID != "tenant-wide" {
		t.Fatalf("untrusted policy=%+v ok=%v", policy, ok)
	}
}
