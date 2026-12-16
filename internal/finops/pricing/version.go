package pricing

import (
	"context"
	"errors"
	"time"

	"github.com/F31/liteAIG/internal/tenancy"
)

// VersionRecord is one tenant-scoped immutable price version.
type VersionRecord struct {
	ID            string
	TenantID      string
	Kind          string
	Version       int
	Status        string
	Currency      string
	Rates         []Rate
	CreatedAt     time.Time
	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	CreatedBy     string
}

// VersionRepository persists immutable price versions. Creating a version
// archives the previous active version for the same tenant/kind.
type VersionRepository interface {
	ListVersions(context.Context, tenancy.TenantScope, string) ([]VersionRecord, error)
	ActiveVersion(context.Context, tenancy.TenantScope, string) (*VersionRecord, error)
	CreateVersion(context.Context, tenancy.TenantScope, VersionRecord) (VersionRecord, error)
	ActivateVersion(context.Context, tenancy.TenantScope, string, string) error
	ListProjectPriceOverrides(context.Context, tenancy.TenantScope, string) ([]ProjectPriceOverride, error)
	UpsertProjectPriceOverride(context.Context, tenancy.TenantScope, ProjectPriceOverride) error
	RemoveProjectPriceOverride(context.Context, tenancy.TenantScope, string, string) error
	CreateBillingSnapshot(context.Context, tenancy.TenantScope, string, string, []LedgerEntry) (int, error)
	SettleBillingPeriod(context.Context, tenancy.TenantScope, string, string, []LedgerEntry) (int, error)
	ReopenBillingPeriod(context.Context, tenancy.TenantScope, string, string) error
	RequestBillingSettlement(context.Context, tenancy.TenantScope, string, string, string) (BillingSettlementRequest, error)
	GetBillingSettlementRequest(context.Context, tenancy.TenantScope, string) (*BillingSettlementRequest, error)
	DecideBillingSettlement(context.Context, tenancy.TenantScope, string, string, string, string) error
	ListBillingSettlementRequests(context.Context, tenancy.TenantScope) ([]BillingSettlementRequest, error)
	ListBillingSettlementEvents(context.Context, tenancy.TenantScope, string, int, int) ([]BillingSettlementEvent, error)
	CreateBillingExportJob(context.Context, tenancy.TenantScope, string, string, string, string, string) (BillingExportJob, error)
	ListBillingExportJobs(context.Context, tenancy.TenantScope, int) ([]BillingExportJob, error)
	GetBillingExportJob(context.Context, tenancy.TenantScope, string) (*BillingExportJob, error)
	ClaimBillingExportJob(context.Context, tenancy.TenantScope, string) (bool, error)
	RequeueBillingExportJobs(context.Context, tenancy.TenantScope, int) (int, error)
	CompleteBillingExportJob(context.Context, tenancy.TenantScope, string, string, string, string, string) error
	RevokeBillingExportJob(context.Context, tenancy.TenantScope, string) error
	LatestBillingSnapshot(context.Context, tenancy.TenantScope) (*BillingSnapshot, error)
	GetBillingSnapshot(context.Context, tenancy.TenantScope, string) (*BillingSnapshot, error)
	ListBillingSnapshots(context.Context, tenancy.TenantScope, string) ([]BillingSnapshot, error)
	ListBillingPeriods(context.Context, tenancy.TenantScope) ([]BillingPeriod, error)
	ListBillingEntries(context.Context, tenancy.TenantScope, string) ([]LedgerEntry, error)
}

var ErrBillingPeriodLocked = errors.New("billing period is locked")
var ErrBillingPeriodNotLocked = errors.New("billing period is not locked")
var ErrSettlementRequestNotFound = errors.New("billing settlement request not found")
var ErrSettlementSelfApproval = errors.New("settlement requester cannot approve their own request")
var ErrBillingExportJobNotFound = errors.New("billing export job not found")

// ProjectPriceOverride is a project/logical-model selling price override.
type ProjectPriceOverride struct {
	TenantID             string
	ProjectID            string
	LogicalModel         string
	Currency             string
	InputPerMillion      float64
	OutputPerMillion     float64
	CacheReadPerMillion  float64
	CacheWritePerMillion float64
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// LedgerEntry is one persisted billed/profitability fact.
type LedgerEntry struct {
	RequestID      string
	TenantID       string
	ProjectID      string
	LogicalModel   string
	BilledAmount   float64
	Currency       string
	ProviderCost   *float64
	GrossMargin    *float64
	PricingVersion string
	PricingSource  string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// BillingSnapshot is the immutable header of one billing ledger snapshot.
type BillingSnapshot struct {
	ID          string
	TenantID    string
	Period      string
	CreatedAt   time.Time
	CreatedBy   string
	EntryCount  int
	TotalBilled float64
	Currency    string
}

type BillingSettlementRequest struct {
	TenantID       string
	Period         string
	Status         string
	RequestedBy    string
	RequestedAt    time.Time
	RequestReason  string
	DecidedBy      string
	DecidedAt      *time.Time
	DecisionReason string
}

type BillingSettlementEvent struct {
	ID         string
	TenantID   string
	Period     string
	Action     string
	ActorID    string
	Reason     string
	OccurredAt time.Time
}

type BillingExportJob struct {
	ID               string
	TenantID         string
	Kind             string
	Period           string
	BaseSnapshotID   string
	TargetSnapshotID string
	Status           string
	Attempts         int
	Revoked          bool
	FileName         string
	Content          string
	Error            string
	CreatedBy        string
	CreatedAt        time.Time
	CompletedAt      *time.Time
}

type BillingPeriod struct {
	Period           string
	Status           string
	LockedAt         *time.Time
	LockedBy         string
	SnapshotCount    int
	LatestSnapshotID string
	AutoClose        bool
}
