package app

import (
	"context"
	"time"

	gatewaycache "github.com/F31/liteAIG/internal/gateway/cache"
	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/gateway/guardrail"
	"github.com/F31/liteAIG/internal/kernel"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/pipeline"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

// pipelineRun is the per-request state and fixed seven-stage flow. Keeping
// mutable request state here avoids shared state on litePipeline and lets each
// stage be read, tested and replaced independently.
type pipelineRun struct {
	pipeline  *litePipeline
	request   *kernel.RequestContext
	started   time.Time
	policy    *guardrail.Policy
	masker    *guardrail.Masker
	plan      *routing.RoutePlan
	result    *execution.Result
	collector *streamCollector
}

func newPipelineRun(p *litePipeline, request *kernel.RequestContext, started time.Time, policy *guardrail.Policy) *pipelineRun {
	return &pipelineRun{pipeline: p, request: request, started: started, policy: policy, masker: policy.NewMasker()}
}

func (s *pipelineRun) execute(ctx context.Context) error {
	defer func() {
		if s.collector != nil {
			s.collector.Close()
		}
	}()
	runner, err := pipeline.NewRunner(s.handlers())
	if err != nil {
		return err
	}
	return runner.Run(ctx, s.request)
}

func (s *pipelineRun) handlers() pipeline.Handlers {
	admission := pipeline.HandlerFunc(func(context.Context, *kernel.RequestContext) (pipeline.Directive, error) {
		return pipeline.Continue, nil
	})
	return pipeline.Handlers{
		Admission:              admission,
		InputGuardrail:         pipeline.HandlerFunc(s.inputGuardrail),
		PolicyCostPreflight:    pipeline.HandlerFunc(s.preflight),
		Resolution:             pipeline.HandlerFunc(s.resolution),
		ExecutionResilience:    pipeline.HandlerFunc(s.execution),
		OutputStreamGuardrail:  pipeline.HandlerFunc(s.outputGuardrail),
		AccountingAndTelemetry: pipeline.HandlerFunc(s.accounting),
	}
}

func (s *pipelineRun) inputGuardrail(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	if err := p.runRequestMiddleware(ctx, req); err != nil {
		return pipeline.Continue, err
	}
	return (guardrail.Handler{Policy: s.policy, Sink: p.events, IDs: p.ids, Clock: p.clock, Masker: s.masker, OnMatch: recordGuardrailMatch}).Handle(ctx, req)
}

func (s *pipelineRun) preflight(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	if err := s.admitRequest(ctx, req); err != nil {
		return pipeline.Continue, err
	}
	// Reversible masking restores original values into responses; keep those
	// values out of the shared exact/semantic cache entirely.
	if s.masker != nil {
		return pipeline.Continue, nil
	}
	// Streaming responses are not cacheable in the Lite profile.
	if req.Request != nil && req.Request.Stream {
		return pipeline.Continue, nil
	}
	return s.lookupCache(ctx, req)
}

func (s *pipelineRun) admitRequest(ctx context.Context, req *kernel.RequestContext) error {
	p := s.pipeline
	// Approval-gated actions are checked before quota is consumed, so a
	// blocked action neither spends rate/budget nor pollutes the cache.
	if _, err := p.approvals.Handle(ctx, req); err != nil {
		return err
	}
	if decision := p.limiter.Allow(req.TenantID(), req.ProjectID(), p.effectiveRatePolicy()); !decision.Allowed {
		return &kernelerrors.Error{Code: "RATE_LIMITED", Message: "rate limit exceeded", RequestID: req.RequestID, Retryable: true}
	}
	// TPM is pre-reserved on the estimate and reconciled against real usage
	// once the provider responds (spec §14.5).
	estimate := p.estimateTokens(req.Request)
	if decision, _ := p.tpm.Reserve(req.TenantID(), req.ProjectID(), estimate); !decision.Allowed {
		return &kernelerrors.Error{Code: "TPM_LIMITED", Message: "token rate limit exceeded", RequestID: req.RequestID, Retryable: true}
	}
	req.TPMEstimated = estimate
	return p.reserveBudget(req)
}

func (s *pipelineRun) lookupCache(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	directive, err := (gatewaycache.Handler{Store: p.store}).Handle(ctx, req)
	if err != nil || directive != pipeline.Continue {
		return directive, err
	}
	// Exact miss: fall back to similarity lookup when the tenant enabled the
	// semantic cache. A hit skips Resolution/Execution (the handler returns
	// SkipResolutionExecution); misses pre-index the vector and the exact
	// write-back in finalize() completes the entry.
	policy := req.Snapshot.CachePolicy()
	if policy.Semantic.Enabled && p.semantic != nil && p.embedder != nil {
		return (gatewaycache.SemanticHandler{
			Store:     p.semantic,
			Exact:     p.store,
			Embedder:  &boundSemanticEmbedder{inner: p.embedder, snapshot: req.Snapshot, request: req, model: policy.Semantic.Model},
			Threshold: policy.Semantic.Threshold,
			Timeout:   p.semanticTimeout,
		}).Handle(ctx, req)
	}
	return directive, nil
}

func (s *pipelineRun) resolution(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	plan, err := p.planRoute(ctx, req)
	if err != nil {
		return pipeline.Continue, err
	}
	s.plan = plan
	if err := p.applyParameterCompatibility(ctx, req, plan); err != nil {
		return pipeline.Continue, err
	}
	req.SelectedDeploymentID = plan.Selected()
	// Context Guard (spec §12.3): strict mode rejects requests whose estimated
	// input exceeds the selected deployment context window before any provider
	// call or TPM/accounting spend.
	if p.contextGuard != nil && p.contextStrict && plan.Selected() != "" {
		if deployment, ok := req.Snapshot.Deployment(plan.Selected()); ok {
			if _, err := p.contextGuard.Check(req.Request, deployment.UpstreamModel, deployment.ContextWindow); err != nil {
				return pipeline.Continue, &kernelerrors.Error{Code: "CONTEXT_EXCEEDED", Message: "request exceeds the model context window", RequestID: req.RequestID}
			}
		}
	}
	return pipeline.Continue, nil
}

func (s *pipelineRun) execution(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	if req.Request.Stream && req.StreamWriter != nil {
		return s.executeStreaming(ctx, req)
	}
	return s.executeUnary(ctx, req)
}

func (s *pipelineRun) executeStreaming(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	streamGuard := p.streamGuardFor(req, s.policy)
	collector := newStreamCollector(req.StreamWriter, streamGuard, s.started)
	if !s.policy.Shadow() {
		collector.restorer = guardrail.NewStreamRestorer(s.masker)
	}
	collector.budget = p.streamBudget
	s.collector = collector
	attempts, err := p.executor.ExecuteStreamWithPool(ctx, s.plan, req.Snapshot, req.Request, collector, p.credentialPicker(req))
	p.recordUnavailable(ctx, req, attempts)
	if err != nil {
		req.Latency = p.clock.Now().Sub(s.started)
		req.TTFT = collector.TTFT()
		return pipeline.Continue, err
	}
	s.result = &execution.Result{Attempts: attempts}
	if len(attempts) > 0 {
		req.SelectedDeploymentID = attempts[len(attempts)-1].DeploymentID
	}
	req.Response = collector.Response(p.clock.Now())
	if req.Response != nil {
		req.Usage = &req.Response.Usage
		p.recordCredentialQuota(req, successfulCredential(attempts), req.Usage.TotalTokens())
	}
	s.finishExecution(req, collector.TTFT())
	return pipeline.Continue, nil
}

func (s *pipelineRun) executeUnary(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	result, err := p.executor.ExecuteWithPool(ctx, s.plan, req.Snapshot, req.Request, p.credentialPicker(req))
	s.result = result
	if result != nil {
		p.recordUnavailable(ctx, req, result.Attempts)
	}
	if err != nil {
		req.Latency = p.clock.Now().Sub(s.started)
		return pipeline.Continue, err
	}
	req.Response = result.Response
	req.SelectedDeploymentID = result.DeploymentID
	if result.Response != nil {
		req.Usage = &result.Response.Usage
		p.recordCredentialQuota(req, successfulCredential(result.Attempts), req.Usage.TotalTokens())
	}
	s.finishExecution(req, 0)
	return pipeline.Continue, nil
}

func (s *pipelineRun) finishExecution(req *kernel.RequestContext, ttft time.Duration) {
	p := s.pipeline
	req.Latency = p.clock.Now().Sub(s.started)
	req.TTFT = ttft
	if req.SelectedDeploymentID == "" {
		return
	}
	if key := conversationAffinityKey(req); key != "" && p.affinity != nil {
		p.affinity.Record(key, req.SelectedDeploymentID)
	}
	if p.metrics != nil {
		p.metrics.begin(req.TenantID(), req.SelectedDeploymentID)
	}
}

func (s *pipelineRun) outputGuardrail(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	handler := guardrail.Handler{Policy: s.policy, Output: true, Sink: p.events, IDs: p.ids, Clock: p.clock, Masker: s.masker, OnMatch: recordGuardrailMatch}
	if s.policy.JudgeEnabled() || s.policy.GroundednessEnabled() {
		handler.Groundedness = p.groundednessFor(s.policy)
		handler.Judge = p.judgeFor(req, s.policy)
		if action := s.policy.JudgeAction(); action != "" {
			handler.Action = action
		}
	}
	directive, err := handler.Handle(ctx, req)
	if err != nil {
		return directive, err
	}
	if err := p.runResponseMiddleware(ctx, req); err != nil {
		return pipeline.Continue, err
	}
	return directive, nil
}

func (s *pipelineRun) accounting(ctx context.Context, req *kernel.RequestContext) (pipeline.Directive, error) {
	p := s.pipeline
	if req.Err != nil {
		if err := p.finalizeFailure(ctx, req, s.plan, s.result, req.Err); err != nil {
			return pipeline.Continue, err
		}
		p.reconcileTPM(req)
		p.recordRoutingMetrics(req, false)
		return pipeline.Continue, nil
	}
	if req.Response == nil {
		p.reconcileTPM(req)
		return pipeline.Continue, nil
	}
	if err := p.finalize(ctx, req, s.plan, s.result); err != nil {
		return pipeline.Continue, err
	}
	p.emitFileAccessEvent(ctx, req)
	p.reconcileTPM(req)
	p.recordRoutingMetrics(req, true)
	return pipeline.Continue, nil
}
