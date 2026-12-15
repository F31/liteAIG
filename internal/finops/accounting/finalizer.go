package accounting

import (
	"context"
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/kernel/contracts"
)

type FinalizerConfig struct{ Timeout time.Duration }

func NewFinalizer(config FinalizerConfig, repository Repository, budget Budget, sink contracts.EventSink, facts Facts) (*Finalizer, error) {
	if config.Timeout <= 0 || repository == nil {
		return nil, errors.New("finalizer timeout and repository are required")
	}
	return &Finalizer{repository: repository, budget: budget, sink: sink, facts: facts, timeout: config.Timeout}, nil
}

// Finalize persists usage facts, settles the budget reservation, and emits the
// completion event as three independent best-effort steps under one timeout.
// Budget settlement always runs even if usage persistence fails, so a database
// or spool outage cannot leak a reservation or forget actual token spend.
func (f *Finalizer) Finalize(ctx context.Context) (Result, error) {
	f.once.Do(func() {
		finalCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), f.timeout)
		defer cancel()
		var repoErr, budgetErr error
		f.result.Created, repoErr = f.repository.Finalize(finalCtx, f.facts)
		if f.budget != nil && f.facts.ReservationID != "" {
			if f.facts.ActualTokens == nil {
				budgetErr = f.budget.Release(f.facts.BudgetPolicyID, f.facts.ReservationID)
			} else {
				budgetErr = f.budget.Reconcile(f.facts.BudgetPolicyID, f.facts.ReservationID, *f.facts.ActualTokens)
			}
		}
		if repoErr == nil && f.sink != nil {
			f.result.TelemetryError = f.sink.Emit(finalCtx, contracts.DomainEvent{
				ID: f.facts.UsageEventID, Kind: "request.completed", OccurredAt: f.facts.CompletedAt, TenantID: f.facts.TenantID,
				ProjectID: f.facts.ProjectID, RequestID: f.facts.RequestID,
				Attributes: map[string]string{"outcome": f.facts.Outcome, "logical_model": f.facts.LogicalModel, "deployment_id": f.facts.DeploymentID},
			})
		}
		f.err = errors.Join(repoErr, budgetErr)
	})
	return f.result, f.err
}
