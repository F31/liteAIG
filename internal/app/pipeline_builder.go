package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/F31/liteAIG/internal/cache"
	"github.com/F31/liteAIG/internal/contextguard"
	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/finops/budget"
	gatewayapproval "github.com/F31/liteAIG/internal/gateway/approval"
	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/guardrail/builtin"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/platform/coordination"
	"github.com/F31/liteAIG/internal/platform/egress"
	"github.com/F31/liteAIG/internal/platform/secrets"
	redisstore "github.com/F31/liteAIG/internal/platform/storage/redis"
	"github.com/F31/liteAIG/internal/policy/rate"
	"github.com/F31/liteAIG/internal/resilience/circuit"
	"github.com/F31/liteAIG/internal/resilience/credentialpool"
	"github.com/F31/liteAIG/internal/resilience/leasegate"
	"github.com/F31/liteAIG/internal/resilience/retry"
	routing "github.com/F31/liteAIG/internal/routing/model"
	"github.com/F31/liteAIG/internal/tokenizer"
)

func buildRoutingMetrics(opts litePipelineOptions) *routingMetrics {
	metrics := newRoutingMetrics(opts.Clock)
	if opts.RoutingMetricsWindow > 0 {
		metrics.window = opts.RoutingMetricsWindow
	}
	if opts.RoutingFailureThreshold > 0 {
		metrics.failureThreshold = opts.RoutingFailureThreshold
	}
	if opts.RoutingMinSamples > 0 {
		metrics.minSamples = opts.RoutingMinSamples
	}
	if opts.RoutingRecoverySamples > 0 {
		metrics.recoverySamples = opts.RoutingRecoverySamples
	}
	if opts.RoutingMetricsExportLimit > 0 {
		metrics.exportLimit = opts.RoutingMetricsExportLimit
	}
	return metrics
}

var (
	_ routePlanner     = (*routing.Planner)(nil)
	_ pipelineExecutor = (*execution.Executor)(nil)
)

type routingStateStoreSet struct {
	affinity    routing.AffinityStore
	unavailable routing.UnavailableStore
	quota       credentialpool.QuotaStore
}

func buildRoutingStateStores(coord *coordinatorDeps, clock contracts.Clock, ids contracts.IDGenerator, events contracts.EventSink, affinityTTL, unavailableTTL time.Duration) routingStateStoreSet {
	stores := routingStateStoreSet{
		affinity:    routing.NewAffinityCache(affinityTTL, clock.Now),
		unavailable: routing.NewUnavailableCache(unavailableTTL, clock.Now),
		quota:       credentialpool.NewQuotaTracker(clock.Now),
	}
	if coord == nil || coord.client == nil {
		return stores
	}
	// Standard tier: share conversation affinity, deployment cooldowns and
	// credential quota windows across gateway replicas.
	observeFailure := routingStateErrorObserver(events, ids, clock)
	redisAffinity := redisstore.NewRedisAffinityStore(coord.client, affinityTTL)
	redisAffinity.SetErrorObserver(observeFailure)
	redisUnavailable := redisstore.NewRedisUnavailableStore(coord.client, unavailableTTL)
	redisUnavailable.SetErrorObserver(observeFailure)
	redisQuota := redisstore.NewRedisQuotaStore(coord.client, clock.Now)
	redisQuota.SetErrorObserver(observeFailure)
	stores.affinity = routing.NewLayeredAffinityStore(affinityTTL, clock.Now, redisAffinity)
	stores.unavailable = redisUnavailable
	stores.quota = redisQuota
	return stores
}

// litePipelineOptions carries every dependency of the Lite pipeline. The
// struct keeps construction readable and extensible as new collaborators are
// added without positional argument churn.
type litePipelineOptions struct {
	Accounting                  accounting.Repository
	Live                        contracts.TelemetrySink
	IDs                         contracts.IDGenerator
	Clock                       contracts.Clock
	HTTPClient                  *http.Client
	Secrets                     secrets.Provider
	Egress                      egress.Policy
	SettlementCurrency          func(ctx context.Context, tenantID string) (string, error)
	Streams                     *StreamRegistry
	Approvals                   gatewayapproval.Handler
	Events                      contracts.EventSink
	RatePolicy                  rate.Policy
	GatewayTPM                  int64
	Probe                       probeFunc
	Coordinator                 *coordinatorDeps
	ExecPolicy                  retry.Policy
	AffinityTTL                 time.Duration
	UnavailableTTL              time.Duration
	RoutingMetricsWindow        time.Duration
	RoutingFailureThreshold     float64
	RoutingMinSamples           int
	RoutingRecoverySamples      int
	RoutingMetricsExportLimit   int
	SemanticCacheTimeout        time.Duration
	GatewayMaxStreamBytes       int64
	GatewayMaxActiveStreamBytes int64
	Bulkhead                    requestBulkhead
}

// newLitePipeline builds the Lite pipeline with memory/Redis-backed
// coordination selected by opts.Coordinator, a builtin guardrail engine, and
// provider connectors resolved from runtime snapshots.
func newLitePipeline(opts litePipelineOptions) (*litePipeline, error) {
	if opts.AffinityTTL < 0 || opts.UnavailableTTL < 0 {
		return nil, errors.New("routing state TTL must not be negative")
	}
	if opts.SemanticCacheTimeout < 0 {
		return nil, errors.New("semantic cache timeout must not be negative")
	}
	if opts.RoutingMetricsWindow < 0 {
		return nil, errors.New("routing metrics window must not be negative")
	}
	if opts.RoutingFailureThreshold < 0 || opts.RoutingFailureThreshold > 1 {
		return nil, errors.New("routing failure threshold must be between 0 and 1")
	}
	if opts.RoutingMinSamples < 0 {
		return nil, errors.New("routing min samples must not be negative")
	}
	if opts.RoutingRecoverySamples < 0 {
		return nil, errors.New("routing recovery samples must not be negative")
	}
	if opts.RoutingMetricsExportLimit < 0 {
		return nil, errors.New("routing metrics export limit must not be negative")
	}
	if opts.GatewayMaxStreamBytes < 0 || opts.GatewayMaxActiveStreamBytes < 0 {
		return nil, errors.New("stream byte limits must not be negative")
	}
	if opts.GatewayMaxStreamBytes == 0 {
		opts.GatewayMaxStreamBytes = defaultMaxStreamBytes
	}
	if opts.GatewayMaxActiveStreamBytes == 0 {
		opts.GatewayMaxActiveStreamBytes = defaultMaxActiveStreamBytes
	}
	if opts.SemanticCacheTimeout == 0 {
		opts.SemanticCacheTimeout = defaultSemanticCacheTimeout
	}

	engine, err := builtin.New(builtin.Policy{})
	if err != nil {
		return nil, err
	}
	if opts.RatePolicy.RequestsPerMinute <= 0 {
		opts.RatePolicy = defaultLiteRatePolicy
	} else if opts.RatePolicy.Burst <= 0 {
		opts.RatePolicy.Burst = opts.RatePolicy.RequestsPerMinute
	}
	policy := opts.ExecPolicy
	if policy.MaxTotalCalls <= 0 {
		policy = retry.DefaultPolicy()
	}
	policy.BaseBackoff = time.Millisecond
	breaker := circuit.New(circuit.DefaultConfig(), opts.Clock)
	var leaseCoordinator coordination.LeaseCoordinator = coordination.NewMemoryLeaseCoordinator(opts.Clock.Now)
	if opts.Coordinator != nil && opts.Coordinator.leases != nil {
		leaseCoordinator = opts.Coordinator.leases
	}
	leases := leasegate.New(leaseCoordinator, nil)
	var inflightCounter coordination.InflightCounter
	if opts.Coordinator != nil && opts.Coordinator.inflight != nil {
		inflightCounter = opts.Coordinator.inflight
	}
	resolver := newProviderResolver(opts.HTTPClient, opts.Secrets, opts.Egress).WithTimeout(policy.ProviderTimeout)
	executor := execution.New(policy, resolver, breaker, retry.TimerSleeper{}, func() time.Duration { return 0 }).WithLeases(leases)
	var limiter rate.RPM = rate.New(opts.Clock)
	var tpm rate.TPM = rate.NewMeter(opts.Clock, func(_, _ string) int64 { return opts.GatewayTPM })
	if opts.Coordinator != nil && opts.Coordinator.client != nil {
		// Standard tier: enforce RPM/TPM across gateway replicas via Redis.
		limiter = rate.NewRedisLimiter(opts.Coordinator.client, opts.Clock.Now)
		tpm = rate.NewRedisMeter(opts.Coordinator.client, opts.Clock.Now, func(_, _ string) int64 { return opts.GatewayTPM })
	}
	if inflightCounter != nil {
		executor = executor.WithInflight(inflightCounter)
	}
	budgetEnforcer := newBudgetEnforcer(budget.New(opts.Clock))
	if opts.Coordinator != nil && opts.Coordinator.ledger != nil {
		budgetEnforcer = budgetEnforcer.withDistributedLedger(opts.Coordinator.ledger, opts.Clock, opts.Coordinator.alerts)
	}
	var exactStore cache.Store = cache.NewMemoryStore(cache.MemoryConfig{Capacity: 64})
	if opts.Coordinator != nil && opts.Coordinator.client != nil {
		// Standard tier: share the exact cache across gateway replicas. The
		// per-entry TTL from the tenant cache policy still applies.
		exactStore = cache.NewRedisStore(opts.Coordinator.client, time.Hour)
	}
	stores := buildRoutingStateStores(opts.Coordinator, opts.Clock, opts.IDs, opts.Events, opts.AffinityTTL, opts.UnavailableTTL)
	affinityStore := stores.affinity
	unavailableStore := stores.unavailable
	quotaStore := stores.quota
	value := &litePipeline{
		planner:            &routing.Planner{},
		executor:           executor,
		store:              exactStore,
		semantic:           cache.NewMemorySemanticStore(),
		embedder:           &snapshotEmbedder{resolver: resolver},
		judge:              &snapshotJudge{resolver: resolver},
		approvals:          opts.Approvals,
		guardrails:         engine,
		accounting:         opts.Accounting,
		budget:             budgetEnforcer,
		limiter:            limiter,
		ratePolicy:         opts.RatePolicy,
		tokenizer:          tokenizer.New(),
		tpm:                tpm,
		contextGuard:       contextguard.New(tokenizer.New(), true),
		contextStrict:      true,
		metrics:            buildRoutingMetrics(opts),
		affinity:           affinityStore,
		unavailable:        unavailableStore,
		quota:              quotaStore,
		probe:              newProviderHealthProbe(opts.Probe, opts.Clock.Now, providerProbeTTL),
		circuit:            breaker,
		leases:             leases,
		inflight:           inflightCounter,
		streams:            opts.Streams,
		streamBudget:       newStreamBudget(opts.GatewayMaxStreamBytes, opts.GatewayMaxActiveStreamBytes),
		bulkhead:           opts.Bulkhead,
		live:               opts.Live,
		events:             opts.Events,
		ids:                opts.IDs,
		clock:              opts.Clock,
		settlementCurrency: opts.SettlementCurrency,
	}
	value.embedder.record = value.recordAuxiliaryUsage
	value.embedder.reserve = value.reserveAuxiliary
	value.judge.record = value.recordAuxiliaryUsage
	value.judge.reserve = value.reserveAuxiliary
	return value, nil
}
