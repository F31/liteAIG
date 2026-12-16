package app

import (
	"context"
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/finops/pricing"
	gatewaycache "github.com/F31/liteAIG/internal/gateway/cache"
	"github.com/F31/liteAIG/internal/gateway/execution"
	guardraildomain "github.com/F31/liteAIG/internal/guardrail"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/observability"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

// finalizeTool records a tool/agent interaction (success or failure) in
// accounting and the live bus. On failure the reserved budget (if any) is
// released by the finalizer.
// usageFacts carries the per-path differences into the shared usage-recording
// core so the finalize methods cannot drift on accounting fields.
type usageFacts struct {
	logicalModel  string
	deploymentID  string
	outcome       string
	usageSource   string
	inputTokens   int64
	outputTokens  int64
	retries       int
	fallbacks     int
	latency       time.Duration
	agentID       string
	attempts      []accounting.Attempt
	routeEvidence []accounting.RouteEvidence
	// settle records actual tokens against a reservation (success paths only).
	settle bool
	// providerCost, when set, is billed to the tenant in providerCurrency.
	providerCost     *float64
	providerCurrency string
	providerID       string
	ttft             time.Duration
}

// recordUsage builds the immutable accounting facts, runs the finalizer and
// publishes the live event. It is the single place where usage events are
// written, so schema changes touch one function.
func (p *litePipeline) recordUsage(ctx context.Context, request *kernel.RequestContext, facts usageFacts) error {
	usageID, err := p.ids.New()
	if err != nil {
		return err
	}
	now := p.clock.Now()
	value := accounting.Facts{
		UsageEventID: usageID, RequestID: request.RequestID,
		TenantID: request.TenantID(), ProjectID: request.ProjectID(),
		// key_id columns are UUID-typed; the key's internal ID (not the
		// human-facing PublicID hex fragment) is what Postgres accepts.
		KeyID:        request.Key.ID,
		LogicalModel: facts.logicalModel, DeploymentID: facts.deploymentID,
		Outcome: facts.outcome, UsageSource: facts.usageSource,
		InputTokens: facts.inputTokens, OutputTokens: facts.outputTokens,
		RetryCount: facts.retries, FallbackCount: facts.fallbacks,
		LatencyMS:       facts.latency.Milliseconds(),
		SnapshotVersion: request.SnapshotVersion(), SecurityEpoch: request.Snapshot.SecurityEpoch,
		ReceivedAt: request.ReceivedAt, CompletedAt: now,
		AgentID:  facts.agentID,
		Attempts: facts.attempts, RouteEvidence: facts.routeEvidence,
		BudgetPolicyID: request.BudgetPolicyID, ReservationID: request.ReservationID,
		UserID: request.UserID, OrgUnitID: request.OrgUnitID,
		OrgPathSnapshot: request.OrgPathSnapshot, CostCenterID: request.CostCenterID,
		AttributionTrust: request.AttributionTrust,
	}
	if request.Usage != nil {
		value.CacheReadTokens = request.Usage.CacheReadTokens
		value.CacheWriteTokens = request.Usage.CacheWriteTokens
		value.CachedInputTokens = request.Usage.CachedInputTokens
		value.ReasoningTokens = request.Usage.ReasoningTokens
		value.ToolCalls = request.Usage.ToolCalls
		value.Estimated = request.Usage.Estimated
		value.EstimationMethod = request.Usage.EstimationMethod
	}
	if facts.settle && request.ReservationID != "" {
		actual := facts.inputTokens + facts.outputTokens
		if request.Usage != nil {
			actual += request.Usage.CacheReadTokens + request.Usage.CacheWriteTokens
		}
		value.ActualTokens = &actual
	}
	if facts.providerCost != nil {
		value.ProviderCost = facts.providerCost
		value.ProviderCurrency = facts.providerCurrency
	}
	finalizer, err := accounting.NewFinalizer(accounting.FinalizerConfig{Timeout: 5 * time.Second}, p.accounting, p.budget, p.events, value)
	if err != nil {
		return err
	}
	if _, err := finalizer.Finalize(ctx); err != nil {
		return err
	}
	if p.live != nil {
		p.live.PublishLive(contracts.LiveEvent{RequestID: request.RequestID, Outcome: value.Outcome, DeploymentID: value.DeploymentID, LatencyMS: value.LatencyMS})
	}
	p.recordOperationalMetrics(value, facts.providerID, facts.ttft)
	return nil
}

// recordAuxiliaryUsage persists a separate usage/request record for an
// auxiliary provider call (semantic-cache embedding or LLM judge) and links it
// to the parent request. It is deliberately independent of the parent's
// reservation: the parent already settled its budget, while this record keeps
// FinOps and provider-cost visibility complete.
func (p *litePipeline) recordAuxiliaryUsage(ctx context.Context, request *kernel.RequestContext, kind, model, deploymentID string, usage interaction.UnifiedUsage, latency time.Duration, policyID, reservationID string, estimated int64, callErr error) {
	if request == nil || request.Snapshot == nil || request.Request == nil {
		return
	}
	outcome := "success"
	if callErr != nil {
		outcome = "error"
	}
	recordAuxiliaryCall(kind, outcome, usage.TotalTokens())
	id, err := p.ids.New()
	if err != nil {
		if reservationID != "" && p.budget != nil {
			_ = p.budget.Release(policyID, reservationID)
		}
		return
	}
	now := p.clock.Now()
	facts := accounting.Facts{
		UsageEventID: id, RequestID: id, ParentRequestID: request.RequestID,
		TenantID: request.TenantID(), ProjectID: request.ProjectID(), KeyID: request.Key.ID,
		LogicalModel: model, DeploymentID: deploymentID, Outcome: outcome,
		UsageSource: "auxiliary_" + kind, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		LatencyMS: latency.Milliseconds(), SnapshotVersion: request.SnapshotVersion(),
		SecurityEpoch: request.Snapshot.SecurityEpoch, ReceivedAt: now.Add(-latency), CompletedAt: now,
		BudgetPolicyID: policyID, ReservationID: reservationID,
	}
	if callErr == nil {
		actual := usage.TotalTokens()
		facts.ActualTokens = &actual
	}
	if deployment, ok := request.Snapshot.Deployment(deploymentID); ok {
		if cost, priceErr := pricing.PriceCached(pricing.LiteReferencePriceVersion, deployment.UpstreamModel, "USD", usage.InputTokens, usage.OutputTokens, 0, 0); priceErr == nil {
			facts.ProviderCost = &cost
			facts.ProviderCurrency = "USD"
		}
	}
	finalizer, finalizeErr := accounting.NewFinalizer(accounting.FinalizerConfig{Timeout: 5 * time.Second}, p.accounting, p.budget, nil, facts)
	if finalizeErr != nil {
		if reservationID != "" && p.budget != nil {
			_ = p.budget.Release(policyID, reservationID)
		}
		return
	}
	_, _ = finalizer.Finalize(context.WithoutCancel(ctx))
}

func (p *litePipeline) recordOperationalMetrics(value accounting.Facts, providerID string, ttft time.Duration) {
	recordProcessMetrics(providerID, value.Outcome, time.Duration(value.LatencyMS)*time.Millisecond, ttft)
	if p.metricSink == nil {
		return
	}
	labels := map[string]string{"source": value.UsageSource, "outcome": value.Outcome}
	_ = p.metricSink.Record(observability.Metric{Name: "liteaig_requests", Value: 1, Labels: labels})
	_ = p.metricSink.Record(observability.Metric{Name: "liteaig_latency_ms", Value: float64(value.LatencyMS), Labels: labels})
	if value.InputTokens > 0 {
		_ = p.metricSink.Record(observability.Metric{Name: "liteaig_tokens", Value: float64(value.InputTokens), Labels: map[string]string{"kind": "input", "source": value.UsageSource}})
	}
	if value.OutputTokens > 0 {
		_ = p.metricSink.Record(observability.Metric{Name: "liteaig_tokens", Value: float64(value.OutputTokens), Labels: map[string]string{"kind": "output", "source": value.UsageSource}})
	}
}

func routeEvidenceFromPlan(plan *routing.RoutePlan) []accounting.RouteEvidence {
	if plan == nil {
		return nil
	}
	var evidence []accounting.RouteEvidence
	for _, item := range plan.Evidence() {
		exclusions := make([]string, 0, len(item.Exclusions))
		for _, exclusion := range item.Exclusions {
			exclusions = append(exclusions, exclusion.Code)
		}
		evidence = append(evidence, accounting.RouteEvidence{DeploymentID: item.DeploymentID, Eligible: item.Eligible, Exclusions: exclusions})
	}
	return evidence
}

func attemptsFromResult(result *execution.Result) ([]accounting.Attempt, int, int) {
	if result == nil {
		return nil, 0, 0
	}
	var attempts []accounting.Attempt
	retries, fallbacks := 0, 0
	previousDeployment := ""
	for i, attempt := range result.Attempts {
		attempts = append(attempts, accounting.Attempt{DeploymentID: attempt.DeploymentID, Outcome: attempt.Outcome, Number: attempt.Number, Retryable: attempt.Retryable})
		if attempt.Number > 1 {
			retries++
		}
		if i > 0 && attempt.DeploymentID != previousDeployment {
			fallbacks++
		}
		previousDeployment = attempt.DeploymentID
	}
	return attempts, retries, fallbacks
}

func usageSource(source, fallback string) string {
	if source == "" {
		return fallback
	}
	return source
}

func (p *litePipeline) finalize(ctx context.Context, request *kernel.RequestContext, plan *routing.RoutePlan, result *execution.Result) error {
	attempts, retries, fallbacks := attemptsFromResult(result)
	var inputTokens, outputTokens int64
	if request.Usage != nil {
		inputTokens, outputTokens = request.Usage.InputTokens, request.Usage.OutputTokens
	}
	facts := usageFacts{
		logicalModel: request.Request.Model, deploymentID: request.SelectedDeploymentID,
		outcome: "success", usageSource: usageSource(request.Source, "playground"),
		inputTokens: inputTokens, outputTokens: outputTokens,
		retries: retries, fallbacks: fallbacks,
		latency: request.Latency, ttft: request.TTFT,
		attempts: attempts, routeEvidence: routeEvidenceFromPlan(plan),
		settle: true,
	}
	if deployment, ok := request.Snapshot.Deployment(request.SelectedDeploymentID); ok {
		facts.providerID = deployment.ProviderID
		cacheRead, cacheWrite := int64(0), int64(0)
		if request.Usage != nil {
			cacheRead, cacheWrite = request.Usage.CacheReadTokens, request.Usage.CacheWriteTokens
		}
		if cost, err := pricing.PriceCached(pricing.LiteReferencePriceVersion, deployment.UpstreamModel, "USD", inputTokens, outputTokens, cacheRead, cacheWrite); err == nil {
			facts.providerCost = &cost
			facts.providerCurrency = "USD"
			request.ProviderCost = &cost
		}
	}
	if err := p.recordUsage(ctx, request, facts); err != nil {
		return err
	}
	policy := request.Snapshot.CachePolicy()
	if policy.TTLSeconds > 0 {
		if err := gatewaycache.WriteBack(ctx, p.store, request, time.Duration(policy.TTLSeconds)*time.Second); err != nil {
			return err
		}
	}
	return nil
}

func (p *litePipeline) finalizeFailure(ctx context.Context, request *kernel.RequestContext, plan *routing.RoutePlan, result *execution.Result, cause error) error {
	attempts, _, _ := attemptsFromResult(result)
	facts := usageFacts{
		logicalModel: request.Request.Model, deploymentID: request.SelectedDeploymentID,
		outcome: outcomeForError(cause), usageSource: usageSource(request.Source, "playground"),
		latency: request.Latency, ttft: request.TTFT,
		attempts: attempts, routeEvidence: routeEvidenceFromPlan(plan),
	}
	if deployment, ok := request.Snapshot.Deployment(request.SelectedDeploymentID); ok {
		facts.providerID = deployment.ProviderID
	}
	return p.recordUsage(ctx, request, facts)
}

func outcomeForError(err error) string {
	var kernelErr *kernelerrors.Error
	if errors.As(err, &kernelErr) {
		return kernelErr.Code
	}
	var blockErr *guardraildomain.BlockError
	if errors.As(err, &blockErr) {
		return "GUARDRAIL_BLOCKED"
	}
	var upstream *contracts.UpstreamError
	if errors.As(err, &upstream) && upstream.Code != "" {
		return upstream.Code
	}
	if errors.Is(err, routing.ErrNoEligibleDeployment) {
		return "NO_ELIGIBLE_DEPLOYMENT"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "TIMEOUT"
	}
	return "ERROR"
}
