// Package execution invokes a fixed route plan with bounded resilience.
package execution

import (
	"context"
	cryptorand "crypto/rand"
	"errors"
	"math/big"
	"sync/atomic"
	"time"

	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/resilience/retry"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

type Resolver interface {
	Resolve(snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment) (contracts.InteractionInvoker, bool)
}
type Circuit interface {
	Allow(string, string) bool
	Record(string, string, bool)
}

type LeaseGate interface {
	Acquire(ctx context.Context, scope, deploymentID, credentialID string, capacity int, ttl time.Duration) (bool, string, error)
	Release(ctx context.Context, scope, leaseID string) error
}

// InflightCounter tracks shared (cross-process) in-flight attempt counts for
// quota-aware credential selection. It is optional: executors built without
// one (via WithInflight) skip tracking entirely.
type InflightCounter interface {
	Incr(ctx context.Context, scope string) (int64, error)
	Decr(ctx context.Context, scope string) error
	Get(ctx context.Context, scope string) (int64, error)
}

type Attempt struct {
	DeploymentID      string
	CredentialID      string
	Number            int
	Outcome           string
	Retryable         bool
	Unavailable       bool
	UnavailableReason string
}
type Result struct {
	Response     *interaction.UnifiedResponse
	Attempts     []Attempt
	DeploymentID string
}

// firstTokenTimeoutError marks a streaming attempt that produced no first byte
// within the first-token deadline. It is retryable, but the stalled deployment
// must not be retried before the plan fails over.
type firstTokenTimeoutError struct{ timeout time.Duration }

func (e *firstTokenTimeoutError) Error() string {
	return "stream first token timeout after " + e.timeout.String()
}

type Executor struct {
	policy   retry.Policy
	resolver Resolver
	circuit  Circuit
	leases   LeaseGate
	sleeper  retry.Sleeper
	jitter   func() time.Duration
	inflight InflightCounter
}

// CredentialPicker yields the next credential for an attempt.
type CredentialPicker interface {
	Next() (string, error)
}

// CredentialResolver additionally resolves an invoker for a specific credential.
type CredentialResolver interface {
	Resolver
	ResolveCredential(snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment, credentialID string) (contracts.InteractionInvoker, bool)
}

func New(policy retry.Policy, resolver Resolver, circuit Circuit, sleeper retry.Sleeper, jitter func() time.Duration) *Executor {
	if jitter == nil {
		jitter = func() time.Duration {
			if policy.BaseBackoff <= 0 {
				return 0
			}
			value, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(policy.BaseBackoff)))
			if err != nil {
				return 0
			}
			return time.Duration(value.Int64())
		}
	}
	return &Executor{policy: policy, resolver: resolver, circuit: circuit, sleeper: sleeper, jitter: jitter}
}

func (e *Executor) WithLeases(leases LeaseGate) *Executor {
	e.leases = leases
	return e
}

// WithPolicy returns a shallow executor clone using a different resilience
// policy. The resolver, circuit, leases and inflight counter stay shared.
func (e *Executor) WithPolicy(policy retry.Policy) *Executor {
	if e == nil {
		return nil
	}
	clone := *e
	clone.policy = policy
	return &clone
}

// WithInflight attaches a shared inflight counter used to feed quota-aware
// credential selection (least_inflight / quota_aware) across processes.
func (e *Executor) WithInflight(inflight InflightCounter) *Executor {
	e.inflight = inflight
	return e
}

// attemptCall performs one bounded call against a deployment. For streams it
// reports committed=true as soon as the first byte left, which forbids replay.
type attemptCall func(totalCtx context.Context, invoker contracts.InteractionInvoker, deployment runtime.Deployment, credentialID string, request *interaction.UnifiedRequest) (response *interaction.UnifiedResponse, committed bool, err error)

// runPlan walks the route plan with the shared resilience contract: circuit
// gate, capacity lease, per-attempt timeout, retryable backoff and final
// LEASE_BUSY / exhausted classification. Execute and ExecuteStream differ
// only in the call step, so both delegate here.
func (e *Executor) runPlan(ctx context.Context, plan *routing.RoutePlan, snapshot *runtime.TenantRuntimeSnapshot, request *interaction.UnifiedRequest, call attemptCall, pickerFor func(runtime.Deployment) (CredentialPicker, error), stopOnCommitted bool) ([]Attempt, *interaction.UnifiedResponse, string, error) {
	totalCtx, cancel := e.totalContext(ctx, stopOnCommitted)
	defer cancel()
	credentialResolver, pooled := e.resolver.(CredentialResolver)
	if pickerFor != nil && !pooled {
		pickerFor = nil
	}
	var attempts []Attempt
	var last error
	leaseBlocked := false
	calls := 0
	for _, deploymentID := range plan.Fallback() {
		deployment, ok := snapshot.Deployment(deploymentID)
		if !ok {
			continue
		}
		var picker CredentialPicker
		if pickerFor != nil {
			var pickerErr error
			picker, pickerErr = pickerFor(deployment)
			if pickerErr != nil || picker == nil {
				continue
			}
		}
		invoker, resolved := e.resolver.Resolve(snapshot, deployment)
		if picker == nil && !resolved {
			continue
		}
		for attempt := 1; attempt <= e.policy.MaxAttemptsPerDeployment && calls < e.policy.MaxTotalCalls; attempt++ {
			credentialID := deployment.CredentialID
			if picker != nil {
				var pickerErr error
				credentialID, pickerErr = picker.Next()
				if pickerErr != nil {
					break // pool exhausted for this deployment
				}
			}
			if e.circuit != nil && !e.circuit.Allow(deployment.ID, credentialID) {
				if picker != nil {
					continue
				}
				break
			}
			if picker != nil {
				var credentialOK bool
				invoker, credentialOK = credentialResolver.ResolveCredential(snapshot, deployment, credentialID)
				if !credentialOK {
					continue
				}
			}
			leaseScope, leaseID, leased, err := e.acquireLease(totalCtx, snapshot, deployment, credentialID)
			if err != nil {
				return attempts, nil, "", err
			}
			if !leased {
				leaseBlocked = true
				if picker != nil {
					continue
				}
				break
			}
			calls++
			decrement := e.trackInflight(snapshot, deployment, credentialID)
			response, committed, err := call(totalCtx, invoker, deployment, credentialID, request)
			decrement()
			_ = e.releaseLease(context.Background(), leaseScope, leaseID)
			if err == nil {
				if e.circuit != nil {
					e.circuit.Record(deployment.ID, credentialID, true)
				}
				attempts = append(attempts, Attempt{DeploymentID: deployment.ID, CredentialID: credentialID, Number: attempt, Outcome: "success"})
				return attempts, response, deployment.ID, nil
			}
			normalized := invoker.NormalizeError(err)
			var firstToken *firstTokenTimeoutError
			isFirstToken := errors.As(err, &firstToken)
			outcome, retryable := normalized.Code, normalized.Retryable
			if isFirstToken {
				outcome, retryable = "first_token_timeout", true
			}
			last = err
			attempts = append(attempts, Attempt{DeploymentID: deployment.ID, CredentialID: credentialID, Number: attempt, Outcome: outcome, Retryable: retryable, Unavailable: normalized.Unavailable, UnavailableReason: normalized.UnavailableReason})
			// Record the failure before any early return: a half-open probe
			// that fails with a non-retryable error must still be observed, or
			// the breaker stays half-open forever and the deployment is
			// excluded from routing permanently.
			if e.circuit != nil {
				e.circuit.Record(deployment.ID, credentialID, false)
			}
			if isFirstToken {
				// A pre-commit first-token stall is invisible to the client, so
				// fail over to the next deployment immediately instead of
				// burning retries on the same stalled one.
				break
			}
			if stopOnCommitted && committed {
				return attempts, nil, "", err
			}
			if !normalized.Retryable {
				if normalized.Failover {
					// Deployment-scoped failure (e.g. model/no channel): do
					// not retry the same deployment, move to the next plan entry.
					break
				}
				return attempts, nil, "", err
			}
			if attempt < e.policy.MaxAttemptsPerDeployment && calls < e.policy.MaxTotalCalls {
				if err := e.sleeper.Sleep(totalCtx, e.policy.Backoff(attempt, e.jitter())); err != nil {
					return attempts, nil, "", err
				}
			}
		}
	}
	if last == nil {
		if leaseBlocked {
			last = &kernelerrors.Error{Code: "LEASE_BUSY", Message: "all deployments at capacity", Retryable: true}
		} else {
			last = errors.New("route plan exhausted")
		}
	}
	return attempts, nil, "", last
}

// totalContext applies the policy's overall deadline. Streams use
// StreamTotalTimeout, where zero means "no overall deadline" and the per-chunk
// idle timer remains the liveness bound.
func (e *Executor) totalContext(ctx context.Context, stream bool) (context.Context, context.CancelFunc) {
	timeout := e.policy.TotalTimeout
	if stream {
		timeout = e.policy.StreamTotalTimeout
	}
	if timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, timeout)
}

// boundedCall invokes the deployment with a per-attempt timeout.
func (e *Executor) boundedCall(totalCtx context.Context, invoker contracts.InteractionInvoker, deployment runtime.Deployment, credentialID string, request *interaction.UnifiedRequest) (*interaction.UnifiedResponse, bool, error) {
	callCtx, stop := context.WithTimeout(totalCtx, e.policy.AttemptTimeout)
	defer stop()
	response, err := invoker.Invoke(callCtx, contracts.InvocationRequest{Target: contracts.TargetRef{Kind: "model", ID: deployment.ID}, CredentialID: credentialID, Request: request})
	if err != nil {
		return nil, false, err
	}
	return response.Response, false, nil
}

// streamCall runs the deployment through streamAttempt (idle timeout +
// commit tracking) and never returns a response body.
func (e *Executor) streamCall(writer contracts.StreamWriter) attemptCall {
	return func(totalCtx context.Context, invoker contracts.InteractionInvoker, deployment runtime.Deployment, credentialID string, request *interaction.UnifiedRequest) (*interaction.UnifiedResponse, bool, error) {
		committed, err := e.streamAttempt(totalCtx, invoker, deployment, credentialID, request, writer)
		return nil, committed, err
	}
}

func (e *Executor) Execute(ctx context.Context, plan *routing.RoutePlan, snapshot *runtime.TenantRuntimeSnapshot, request *interaction.UnifiedRequest) (*Result, error) {
	attempts, response, deploymentID, last := e.runPlan(ctx, plan, snapshot, request, e.boundedCall, nil, false)
	return &Result{Response: response, Attempts: attempts, DeploymentID: deploymentID}, last
}

// ExecuteWithPool selects a credential per attempt from the pool rotation order,
// rotating on retryable failures and recording per-credential attribution.
func (e *Executor) ExecuteWithPool(
	ctx context.Context,
	plan *routing.RoutePlan,
	snapshot *runtime.TenantRuntimeSnapshot,
	request *interaction.UnifiedRequest,
	pickerFor func(runtime.Deployment) (CredentialPicker, error),
) (*Result, error) {
	if _, ok := e.resolver.(CredentialResolver); !ok {
		return e.Execute(ctx, plan, snapshot, request)
	}
	attempts, response, deploymentID, last := e.runPlan(ctx, plan, snapshot, request, e.boundedCall, pickerFor, false)
	return &Result{Response: response, Attempts: attempts, DeploymentID: deploymentID}, last
}

func (e *Executor) ExecuteStream(ctx context.Context, plan *routing.RoutePlan, snapshot *runtime.TenantRuntimeSnapshot, request *interaction.UnifiedRequest, writer contracts.StreamWriter) ([]Attempt, error) {
	attempts, _, _, last := e.runPlan(ctx, plan, snapshot, request, e.streamCall(writer), nil, true)
	return attempts, last
}

// ExecuteStreamWithPool is the streaming counterpart of ExecuteWithPool: the
// credential is chosen per attempt from the pool order, carrying the same
// rotation, quota-aware selection, attribution and failover semantics.
func (e *Executor) ExecuteStreamWithPool(
	ctx context.Context,
	plan *routing.RoutePlan,
	snapshot *runtime.TenantRuntimeSnapshot,
	request *interaction.UnifiedRequest,
	writer contracts.StreamWriter,
	pickerFor func(runtime.Deployment) (CredentialPicker, error),
) ([]Attempt, error) {
	if _, ok := e.resolver.(CredentialResolver); !ok {
		return e.ExecuteStream(ctx, plan, snapshot, request, writer)
	}
	attempts, _, _, last := e.runPlan(ctx, plan, snapshot, request, e.streamCall(writer), pickerFor, true)
	return attempts, last
}

func (e *Executor) acquireLease(ctx context.Context, snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment, credentialID string) (string, string, bool, error) {
	if e.leases == nil || snapshot == nil {
		return "", "", true, nil
	}
	lease, ok := snapshot.Lease(deployment.ID)
	if !ok || lease.Capacity <= 0 || lease.TTLSeconds <= 0 {
		return "", "", true, nil
	}
	scope := "{tenant:" + snapshot.TenantID + "}:deployment:" + deployment.ID
	ok, leaseID, err := e.leases.Acquire(ctx, scope, deployment.ID, credentialID, lease.Capacity, time.Duration(lease.TTLSeconds)*time.Second)
	if err != nil {
		return "", "", false, err
	}
	// Capacity busy (or circuit-open via the gate) is a normal routing
	// condition, not an error: the caller must fall through to the next
	// deployment/credential in the plan. Surfacing it as an error here made
	// the fallback paths dead code and killed the whole request.
	if !ok {
		return "", "", false, nil
	}
	return scope, leaseID, true, nil
}

func (e *Executor) releaseLease(ctx context.Context, scope, leaseID string) error {
	if e.leases == nil || scope == "" || leaseID == "" {
		return nil
	}
	return e.leases.Release(ctx, scope, leaseID)
}

// inflightScope names the shared per-deployment+credential counter for
// quota-aware selection. It mirrors the pipeline's observer scope so the count
// a pool strategy reads matches what the executor updates.
func inflightScope(tenantID, deploymentID, credentialID string) string {
	return "{tenant:" + tenantID + "}:deployment:" + deploymentID + ":credential:" + credentialID
}

// trackInflight marks one in-flight attempt against the shared counter and
// returns the deferred decrement. Without a counter it is a no-op.
func (e *Executor) trackInflight(snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment, credentialID string) func() {
	if e.inflight == nil || snapshot == nil {
		return func() {}
	}
	scope := inflightScope(snapshot.TenantID, deployment.ID, credentialID)
	_, _ = e.inflight.Incr(context.Background(), scope)
	return func() {
		_ = e.inflight.Decr(context.Background(), scope)
	}
}

func (e *Executor) streamAttempt(ctx context.Context, invoker contracts.InteractionInvoker, deployment runtime.Deployment, credentialID string, request *interaction.UnifiedRequest, writer contracts.StreamWriter) (bool, error) {
	// A healthy stream may run far longer than a non-streaming completion.
	// There is deliberately no per-attempt or total deadline here; the
	// first-token and idle timers below are the liveness bounds.
	attemptCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	tracking := &trackingWriter{target: writer, activity: make(chan struct{}, 1)}
	result := make(chan error, 1)
	go func() {
		result <- invoker.Stream(attemptCtx, contracts.InvocationRequest{Target: contracts.TargetRef{Kind: "model", ID: deployment.ID}, CredentialID: credentialID, Request: request}, tracking)
	}()
	// Before the first token the attempt may still fail over invisibly, so a
	// first-token deadline applies. Once the first chunk commits, switch to
	// the idle deadline (which bounds gaps between chunks).
	firstTokenTimeout := e.policy.FirstTokenTimeout
	if firstTokenTimeout <= 0 || (e.policy.StreamIdleTimeout > 0 && firstTokenTimeout > e.policy.StreamIdleTimeout) {
		// Never wait longer for the first byte than for an inter-chunk gap.
		firstTokenTimeout = e.policy.StreamIdleTimeout
	}
	firstToken := true
	var timer *time.Timer
	var timerC <-chan time.Time
	if firstTokenTimeout > 0 {
		timer = time.NewTimer(firstTokenTimeout)
		timerC = timer.C
		defer timer.Stop()
	}
	for {
		select {
		case err := <-result:
			return tracking.committed.Load(), err
		case <-tracking.activity:
			firstToken = false
			if timer != nil {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				if e.policy.StreamIdleTimeout > 0 {
					timer.Reset(e.policy.StreamIdleTimeout)
					timerC = timer.C
				} else {
					timerC = nil
				}
			}
		case <-timerC:
			cancel()
			<-result
			if tracking.committed.Load() {
				return true, context.DeadlineExceeded
			}
			if firstToken {
				return false, &firstTokenTimeoutError{timeout: firstTokenTimeout}
			}
			return false, context.DeadlineExceeded
		case <-ctx.Done():
			cancel()
			return tracking.committed.Load(), ctx.Err()
		}
	}
}

type trackingWriter struct {
	target    contracts.StreamWriter
	activity  chan struct{}
	committed atomic.Bool
}

func (w *trackingWriter) WriteChunk(ctx context.Context, chunk contracts.StreamChunk) error {
	w.committed.Store(true)
	if err := w.target.WriteChunk(ctx, chunk); err != nil {
		return err
	}
	select {
	case w.activity <- struct{}{}:
	default:
	}
	return nil
}

type StaticResolver map[string]contracts.InteractionInvoker

func (r StaticResolver) Resolve(_ *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment) (contracts.InteractionInvoker, bool) {
	value, ok := r[deployment.ID]
	return value, ok
}

func (r StaticResolver) ResolveCredential(_ *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment, credentialID string) (contracts.InteractionInvoker, bool) {
	value, ok := r[deployment.ID+":"+credentialID]
	if !ok {
		return r.Resolve(nil, deployment)
	}
	return value, true
}
