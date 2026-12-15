package app

import (
	"context"
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/cache"
	"github.com/F31/liteAIG/internal/contextguard"
	"github.com/F31/liteAIG/internal/finops/accounting"
	gatewayapproval "github.com/F31/liteAIG/internal/gateway/approval"
	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/gateway/guardrail"
	gatewaymiddleware "github.com/F31/liteAIG/internal/gateway/middleware"
	guardraildomain "github.com/F31/liteAIG/internal/guardrail"
	"github.com/F31/liteAIG/internal/guardrail/builtin"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/observability"
	"github.com/F31/liteAIG/internal/platform/coordination"
	"github.com/F31/liteAIG/internal/policy/rate"
	"github.com/F31/liteAIG/internal/resilience/circuit"
	"github.com/F31/liteAIG/internal/resilience/credentialpool"
	"github.com/F31/liteAIG/internal/resilience/leasegate"
	routing "github.com/F31/liteAIG/internal/routing/model"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/F31/liteAIG/internal/tokenizer"
)

// requestBulkhead enforces per-tenant/project/model concurrency isolation
// after admission resolves the request identity.
type requestBulkhead interface {
	Acquire(ctx context.Context, key string) (func(), error)
}

// routePlanner is the routing dependency of the pipeline. Planner is the
// production implementation; the interface keeps the pipeline testable and
// lets alternative planning policies plug in without touching request flow.
type routePlanner interface {
	Plan(routing.Input) (*routing.RoutePlan, error)
}

// pipelineExecutor is the provider execution dependency. The production
// executor owns retries, credentials and failover; the pipeline only supplies
// the plan, snapshot and request.
type pipelineExecutor interface {
	ExecuteWithPool(context.Context, *routing.RoutePlan, *runtime.TenantRuntimeSnapshot, *interaction.UnifiedRequest, func(runtime.Deployment) (execution.CredentialPicker, error)) (*execution.Result, error)
	ExecuteStreamWithPool(context.Context, *routing.RoutePlan, *runtime.TenantRuntimeSnapshot, *interaction.UnifiedRequest, contracts.StreamWriter, func(runtime.Deployment) (execution.CredentialPicker, error)) ([]execution.Attempt, error)
}

// litePipeline owns the pipeline collaborators. Request flow lives in
// pipelineRun; routing, accounting, governance, budget and events helpers are
// split by responsibility into sibling files.
type litePipeline struct {
	tracer             *observability.Tracer
	metricSink         *observability.MetricSink
	planner            routePlanner
	executor           pipelineExecutor
	store              cache.Store
	semantic           cache.SemanticStore
	embedder           *snapshotEmbedder
	judge              *snapshotJudge
	approvals          gatewayapproval.Handler
	guardrails         *builtin.Engine
	externalGuardrail  guardraildomain.ExternalProvider
	externalFailMode   guardraildomain.ExternalFailMode
	accounting         accounting.Repository
	budget             *budgetEnforcer
	limiter            rate.RPM
	ratePolicy         rate.Policy
	tokenizer          *tokenizer.Registry
	tpm                rate.TPM
	contextGuard       *contextguard.Guard
	contextStrict      bool
	metrics            *routingMetrics
	semanticTimeout    time.Duration
	affinity           routing.AffinityStore
	unavailable        routing.UnavailableStore
	quota              credentialpool.QuotaStore
	middleware         *gatewaymiddleware.Chain
	probe              routeHealthProbe
	circuit            *circuit.Breaker
	leases             *leasegate.Gate
	inflight           coordination.InflightCounter
	streams            *StreamRegistry
	streamBudget       *streamBudget
	bulkhead           requestBulkhead
	live               contracts.TelemetrySink
	events             contracts.EventSink
	ids                contracts.IDGenerator
	clock              contracts.Clock
	settlementCurrency func(ctx context.Context, tenantID string) (string, error)
}

var defaultLiteRatePolicy = rate.Policy{RequestsPerMinute: 600, Burst: 600}

const defaultSemanticCacheTimeout = 2 * time.Second

// effectiveRatePolicy returns the configured gateway rate policy, falling back
// to the built-in default for pipelines constructed without an explicit one.
func requestBulkheadKey(request *kernel.RequestContext) string {
	if request == nil {
		return ""
	}
	model := ""
	if request.Request != nil {
		model = request.Request.Model
	}
	return request.TenantID() + "\x00" + request.ProjectID() + "\x00" + model
}

func (p *litePipeline) effectiveRatePolicy() rate.Policy {
	if p.ratePolicy.RequestsPerMinute <= 0 {
		return defaultLiteRatePolicy
	}
	return p.ratePolicy
}

// Run implements playground.Pipeline. It establishes per-request context and
// lifecycle concerns, then delegates the fixed stage sequence to pipelineRun.
func (p *litePipeline) Run(ctx context.Context, request *kernel.RequestContext) (runErr error) {
	if request == nil || request.Request == nil || request.Snapshot == nil {
		return errors.New("lite pipeline requires a complete request context")
	}
	ctx = tenancy.WithTenant(ctx, request.TenantID())
	if p.tracer != nil {
		var span observability.RequestSpan
		ctx, span = p.tracer.Start(ctx, request, "liteaig.pipeline")
		defer func() { span.End(ctx, runErr) }()
	}
	if p.bulkhead != nil {
		release, err := p.bulkhead.Acquire(ctx, requestBulkheadKey(request))
		if err != nil {
			return &kernelerrors.Error{Code: "GATEWAY_OVERLOADED", Message: "gateway is overloaded", RequestID: request.RequestID, Retryable: true}
		}
		defer release()
	}
	// Long streams are tracked in the stream registry so drain can wait for
	// them with the longer stream timeout, and no new ones start mid-drain.
	if request.Request.Stream && request.StreamWriter != nil && p.streams != nil {
		streamID, ok := p.streams.Register()
		if !ok {
			return &kernelerrors.Error{Code: "DRAINING", Message: "server is draining", RequestID: request.RequestID, Retryable: true}
		}
		defer p.streams.Unregister(streamID)
	}
	if p.circuit != nil {
		p.circuit.SetConfig(breakerConfigFromSnapshot(request.Snapshot.CircuitConfig()))
	}
	started := p.clock.Now()
	policy, err := guardrail.CompilePolicy(request.Snapshot, p.guardrails)
	if err != nil {
		return err
	}
	policy = policy.ShadowFor(request.TenantID() + "\x00" + request.ProjectID())
	if policy.Enabled() {
		recordGuardrailRequest(policy.Shadow())
	}
	return newPipelineRun(p, request, started, policy).execute(ctx)
}
