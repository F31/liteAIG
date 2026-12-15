package app

import (
	"context"
	"time"

	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/resilience/credentialpool"
)

// inflightObserver returns a per-credential inflight reader scoped to one
// deployment for the credential pool's least_inflight / quota_aware selection.
// The scope matches the executor's inflightScope so cross-process counts are
// consistent.
func (p *litePipeline) inflightObserver(tenantID, deploymentID string) func(credentialID string) int {
	return func(credentialID string) int {
		scope := "{tenant:" + tenantID + "}:deployment:" + deploymentID + ":credential:" + credentialID
		value, err := p.inflight.Get(context.Background(), scope)
		if err != nil {
			return 0
		}
		return int(value)
	}
}

func (p *litePipeline) clockNow() func() time.Time {
	if p != nil && p.clock != nil {
		return p.clock.Now
	}
	return time.Now
}

// credentialState builds the dynamic pool state for one deployment: circuit,
// shared inflight counts, and per-credential quota window usage for the
// quota_aware / pace-aware selection.
func (p *litePipeline) credentialState(req *kernel.RequestContext, snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment) *credentialpool.SnapshotState {
	state := credentialpool.NewSnapshotState(snapshot, deployment.ID)
	if p.circuit != nil {
		state.WithCircuit(p.circuit.Open)
	}
	tenantID := ""
	if req != nil {
		tenantID = req.TenantID()
	}
	if tenantID == "" && snapshot != nil {
		tenantID = snapshot.TenantID
	}
	if p.inflight != nil && req != nil {
		// Shared (Redis-backed when a coordinator is configured) inflight
		// counts feed least_inflight / quota_aware across processes.
		state.WithInflight(p.inflightObserver(tenantID, deployment.ID))
	}
	if p.quota != nil && snapshot != nil {
		quotaBatch := p.prefetchQuotaBatch(tenantID, snapshot, deployment)
		state.WithQuota(func(credentialID string) (float64, float64) {
			credential, ok := snapshot.Credential(credentialID)
			if !ok || credential.QuotaTokens <= 0 || credential.QuotaWindowSeconds <= 0 {
				return 0, 0
			}
			window := time.Duration(credential.QuotaWindowSeconds) * time.Second
			if quotaBatch != nil {
				if used, found := quotaBatch[credentialpool.QuotaKey{CredentialID: credentialID, Window: window}]; found {
					return used, float64(credential.QuotaTokens)
				}
			}
			return p.quota.Used(tenantID, credentialID, window), float64(credential.QuotaTokens)
		}).WithQuotaWindow(func(credentialID string) time.Duration {
			credential, ok := snapshot.Credential(credentialID)
			if !ok || credential.QuotaWindowSeconds <= 0 {
				return 0
			}
			return time.Duration(credential.QuotaWindowSeconds) * time.Second
		}, p.clockNow())
	}
	return state
}

// prefetchQuotaBatch reads all quota windows for a quota_aware pool in one
// batch when the store supports it. Other strategies do not consult quota
// during selection, so no extra network read is performed for them.
func (p *litePipeline) prefetchQuotaBatch(tenantID string, snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment) map[credentialpool.QuotaKey]float64 {
	batch, ok := p.quota.(credentialpool.QuotaBatchStore)
	if !ok || deployment.PoolID == "" {
		return nil
	}
	pool, ok := snapshot.CredentialPool(deployment.PoolID)
	if !ok || pool.Strategy != string(credentialpool.QuotaAware) {
		return nil
	}
	keys := make([]credentialpool.QuotaKey, 0, len(pool.Members))
	for _, member := range pool.Members {
		credential, found := snapshot.Credential(member.CredentialID)
		if !found || credential.QuotaTokens <= 0 || credential.QuotaWindowSeconds <= 0 {
			continue
		}
		keys = append(keys, credentialpool.QuotaKey{
			CredentialID: member.CredentialID,
			Window:       time.Duration(credential.QuotaWindowSeconds) * time.Second,
		})
	}
	if len(keys) == 0 {
		return nil
	}
	return batch.UsedMany(tenantID, keys)
}

func (p *litePipeline) credentialPicker(req *kernel.RequestContext) func(runtime.Deployment) (execution.CredentialPicker, error) {
	return func(deployment runtime.Deployment) (execution.CredentialPicker, error) {
		state := p.credentialState(req, req.Snapshot, deployment)
		pool, err := credentialpool.FromSnapshot(req.Snapshot, deployment, state)
		if err != nil {
			return nil, err
		}
		return pool.NewPicker(req.RequestID)
	}
}

func successfulCredential(attempts []execution.Attempt) string {
	for i := len(attempts) - 1; i >= 0; i-- {
		if attempts[i].Outcome == "success" {
			return attempts[i].CredentialID
		}
	}
	return ""
}

// recordCredentialQuota adds the completed request's tokens to the successful
// credential's current quota window, feeding quota_aware / pace-aware pool
// selection on the next request.
func (p *litePipeline) recordCredentialQuota(req *kernel.RequestContext, credentialID string, tokens int64) {
	if p == nil || p.quota == nil || req == nil || req.Snapshot == nil || credentialID == "" || tokens <= 0 {
		return
	}
	credential, ok := req.Snapshot.Credential(credentialID)
	if !ok || credential.QuotaTokens <= 0 || credential.QuotaWindowSeconds <= 0 {
		return
	}
	tenantID := req.TenantID()
	if tenantID == "" {
		tenantID = req.Snapshot.TenantID
	}
	p.quota.Add(tenantID, credentialID, time.Duration(credential.QuotaWindowSeconds)*time.Second, tokens)
}
