package credentialpool

import (
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/kernel/runtime"
)

// SnapshotState derives eligibility from a compiled Tenant Runtime Snapshot and
// delegates inflight/cost/quota to optional runtime hooks.
type SnapshotState struct {
	snapshot     *runtime.TenantRuntimeSnapshot
	inflight     func(string) int
	cost         func(string) float64
	quota        func(string) (float64, float64)
	quotaWindow  func(string) time.Duration
	now          func() time.Time
	circuitOpen  func(deploymentID, credentialID string) bool
	deploymentID string
}

// NewSnapshotState builds a pool state over a snapshot with optional hooks.
func NewSnapshotState(snapshot *runtime.TenantRuntimeSnapshot, deploymentID string) *SnapshotState {
	return &SnapshotState{snapshot: snapshot, deploymentID: deploymentID}
}

// WithInflight attaches an inflight observer.
func (s *SnapshotState) WithInflight(fn func(string) int) *SnapshotState { s.inflight = fn; return s }

// WithCost attaches a per-credential cost observer.
func (s *SnapshotState) WithCost(fn func(string) float64) *SnapshotState { s.cost = fn; return s }

// WithQuota attaches a used/limit observer.
func (s *SnapshotState) WithQuota(fn func(string) (float64, float64)) *SnapshotState {
	s.quota = fn
	return s
}

// WithQuotaWindow attaches the quota window length and clock used to pace
// spending across the window.
func (s *SnapshotState) WithQuotaWindow(window func(string) time.Duration, now func() time.Time) *SnapshotState {
	s.quotaWindow = window
	s.now = now
	return s
}

// QuotaWindowElapsed reports how far through the credential's quota window the
// current time is, in [0,1]. It implements PaceState.
func (s *SnapshotState) QuotaWindowElapsed(credentialID string) float64 {
	if s == nil || s.quotaWindow == nil {
		return 0
	}
	window := s.quotaWindow(credentialID)
	if window <= 0 {
		return 0
	}
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	start := now.Truncate(window)
	elapsed := float64(now.Sub(start)) / float64(window)
	if elapsed < 0 {
		return 0
	}
	if elapsed > 1 {
		return 1
	}
	return elapsed
}

// WithCircuit attaches a circuit view keyed by deployment+credential.
func (s *SnapshotState) WithCircuit(fn func(deploymentID, credentialID string) bool) *SnapshotState {
	s.circuitOpen = fn
	return s
}

// Eligible reports enabled credentials whose provider is enabled and whose
// circuit is not open.
func (s *SnapshotState) Eligible(credentialID string) bool {
	credential, ok := s.snapshot.Credential(credentialID)
	if !ok || credential.Status != "enabled" {
		return false
	}
	provider, ok := s.snapshot.Provider(credential.ProviderID)
	if !ok || provider.Status != "enabled" {
		return false
	}
	if s.circuitOpen != nil && s.circuitOpen(s.deploymentID, credentialID) {
		return false
	}
	return true
}

func (s *SnapshotState) Inflight(credentialID string) int {
	if s.inflight == nil {
		return 0
	}
	return s.inflight(credentialID)
}

func (s *SnapshotState) Cost(credentialID string) float64 {
	if s.cost == nil {
		return 0
	}
	return s.cost(credentialID)
}

func (s *SnapshotState) Quota(credentialID string) (float64, float64) {
	if s.quota == nil {
		return 0, 0
	}
	return s.quota(credentialID)
}

// FromSnapshot builds a Pool for a deployment from the compiled snapshot.
func FromSnapshot(snapshot *runtime.TenantRuntimeSnapshot, deployment runtime.Deployment, state State) (*Pool, error) {
	if deployment.PoolID != "" {
		pool, ok := snapshot.CredentialPool(deployment.PoolID)
		if !ok {
			return nil, errors.New("credential pool not found in snapshot")
		}
		members := make([]Member, 0, len(pool.Members))
		for _, member := range pool.Members {
			members = append(members, Member{CredentialID: member.CredentialID, Weight: member.Weight})
		}
		return New(Strategy(pool.Strategy), members, state)
	}
	if deployment.CredentialID == "" {
		return nil, errors.New("deployment has neither pool nor credential")
	}
	return New(RoundRobin, []Member{{CredentialID: deployment.CredentialID}}, state)
}

var _ State = (*SnapshotState)(nil)
