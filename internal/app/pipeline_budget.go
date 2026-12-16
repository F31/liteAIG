package app

import (
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/finops/budget"
	"github.com/F31/liteAIG/internal/identity"
	"github.com/F31/liteAIG/internal/kernel"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/platform/coordination"
)

// reserveAuxiliary reserves budget for an auxiliary provider call using the
// same tenant/project/key policy as the parent request. A nil/zero reservation
// means the tenant has no matching budget policy.
func (p *litePipeline) reserveAuxiliary(request *kernel.RequestContext, estimated int64) (string, string, int64, error) {
	if p == nil || p.budget == nil || request == nil || request.Snapshot == nil {
		return "", "", 0, nil
	}
	policy, ok := budgetPolicyFor(request, p.clock.Now())
	if !ok {
		return "", "", 0, nil
	}
	if estimated <= 0 {
		estimated = 1
	}
	id, err := p.ids.New()
	if err != nil {
		return "", "", 0, err
	}
	reserved, err := p.budget.Reserve(policy, id, estimated)
	if err != nil {
		return "", "", 0, err
	}
	return reserved.PolicyID, reserved.ID, reserved.EstimatedTokens, nil
}

// reconcileTPM settles the pre-reserved TPM tokens against the real usage so
// the meter reflects what the provider actually consumed (spec §14.5).
func (p *litePipeline) reconcileTPM(request *kernel.RequestContext) {
	if p.tpm == nil || request == nil {
		return
	}
	actual := int64(0)
	if request.Usage != nil {
		actual = request.Usage.TotalTokens()
	}
	p.tpm.Reconcile(request.TenantID(), request.ProjectID(), request.TPMEstimated, actual)
}

func (p *litePipeline) reserveBudget(request *kernel.RequestContext) error {
	if p.budget == nil || request == nil || request.Snapshot == nil || request.Request == nil || request.ReservationID != "" {
		return nil
	}
	policy, ok := budgetPolicyFor(request, p.clock.Now())
	if !ok {
		return nil
	}
	reservationID, err := p.ids.New()
	if err != nil {
		return err
	}
	estimate := p.estimateTokens(request.Request)
	reserved, err := p.budget.Reserve(policy, reservationID, estimate)
	if err != nil {
		if errors.Is(err, budget.ErrExceeded) || errors.Is(err, coordination.ErrSliceOvershoot) {
			return &kernelerrors.Error{Code: "BUDGET_EXCEEDED", Message: "token budget exceeded", RequestID: request.RequestID}
		}
		return err
	}
	request.BudgetPolicyID = reserved.PolicyID
	request.ReservationID = reserved.ID
	request.BudgetEstimated = reserved.EstimatedTokens
	request.BudgetSoftWarning = reserved.Warning
	return nil
}

func budgetPolicyFor(request *kernel.RequestContext, now time.Time) (budget.Policy, bool) {
	if request == nil || request.Snapshot == nil {
		return budget.Policy{}, false
	}
	var selected budget.Policy
	selectedScore := -1
	for _, item := range request.Snapshot.BudgetPolicies() {
		if item.TenantID != "" && item.TenantID != request.TenantID() {
			continue
		}
		if item.ProjectID != "" && item.ProjectID != request.ProjectID() {
			continue
		}
		if item.KeyID != "" && item.KeyID != request.Key.PublicID {
			continue
		}
		if item.UserID != "" && (item.UserID != request.UserID || !identity.TrustedAttribution(request.AttributionTrust)) {
			continue
		}
		if item.OrgUnitID != "" && (item.OrgUnitID != request.OrgUnitID || !identity.TrustedAttribution(request.AttributionTrust)) {
			continue
		}
		duration := time.Duration(item.WindowHours) * time.Hour
		if duration <= 0 {
			continue
		}
		score := 0
		if item.ProjectID != "" {
			score++
		}
		if item.KeyID != "" {
			score += 2
		}
		if item.UserID != "" {
			score += 4
		}
		if item.OrgUnitID != "" {
			score += 8
		}
		if score < selectedScore {
			continue
		}
		windowStart := now.Truncate(duration)
		selected = budget.Policy{ID: item.ID, TenantID: item.TenantID, ProjectID: item.ProjectID, KeyID: item.KeyID, Mode: item.Mode, Consistency: item.Consistency, TokenLimit: int64(item.TokenLimit), WindowStart: windowStart, WindowEnd: windowStart.Add(duration)}
		selectedScore = score
	}
	return selected, selectedScore >= 0
}
