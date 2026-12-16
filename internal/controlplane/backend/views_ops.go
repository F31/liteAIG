package backend

import (
	"github.com/F31/liteAIG/internal/observability/audit"

	"time"
)

// DashboardView is the server-aggregated metrics payload (§37.49/50).
type DashboardView struct {
	Requests      int64   `json:"requests"`
	InputTokens   int64   `json:"inputTokens"`
	OutputTokens  int64   `json:"outputTokens"`
	AvgLatencyMS  int64   `json:"avgLatencyMS"`
	ConfigVersion int64   `json:"configVersion"`
	Spend         float64 `json:"spend,omitempty"`
}

// FinOpsView is the cost attribution and optimization payload.
type PricingRateView struct {
	Model                string  `json:"model"`
	LogicalModel         string  `json:"logicalModel,omitempty"`
	DeploymentID         string  `json:"deploymentId,omitempty"`
	Currency             string  `json:"currency"`
	InputPerMillion      float64 `json:"inputPerMillion"`
	OutputPerMillion     float64 `json:"outputPerMillion"`
	CacheReadPerMillion  float64 `json:"cacheReadPerMillion"`
	CacheWritePerMillion float64 `json:"cacheWritePerMillion"`
}

type PricingReferenceView struct {
	Version string            `json:"version"`
	Rates   []PricingRateView `json:"rates"`
}

type PricingPreviewInput struct {
	Kind             string `json:"kind"`
	ProjectID        string `json:"projectId"`
	DeploymentID     string `json:"deploymentId"`
	LogicalModel     string `json:"logicalModel"`
	InputTokens      int64  `json:"inputTokens"`
	OutputTokens     int64  `json:"outputTokens"`
	CacheReadTokens  int64  `json:"cacheReadTokens"`
	CacheWriteTokens int64  `json:"cacheWriteTokens"`
}

type ProfitabilityRow struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	LogicalModel     string  `json:"logicalModel,omitempty"`
	Requests         int64   `json:"requests"`
	PricedRequests   int64   `json:"pricedRequests"`
	UnpricedRequests int64   `json:"unpricedRequests"`
	Billed           float64 `json:"billed"`
	Cost             float64 `json:"cost"`
	GrossMargin      float64 `json:"grossMargin"`
	MarginRate       float64 `json:"marginRate"`
}

type BillingPeriodView struct {
	Period           string `json:"period"`
	Status           string `json:"status"`
	LockedAt         string `json:"lockedAt,omitempty"`
	LockedBy         string `json:"lockedBy,omitempty"`
	SnapshotCount    int    `json:"snapshotCount"`
	LatestSnapshotID string `json:"latestSnapshotId,omitempty"`
	AutoClose        bool   `json:"autoClose"`
}

type BillingSnapshotView struct {
	ID          string  `json:"id"`
	Period      string  `json:"period"`
	CreatedAt   string  `json:"createdAt"`
	CreatedBy   string  `json:"createdBy"`
	EntryCount  int     `json:"entryCount"`
	TotalBilled float64 `json:"totalBilled"`
	Currency    string  `json:"currency"`
}

type BillingSettlementRequestView struct {
	Period         string `json:"period"`
	Status         string `json:"status"`
	RequestedBy    string `json:"requestedBy"`
	RequestedAt    string `json:"requestedAt"`
	RequestReason  string `json:"requestReason"`
	DecidedBy      string `json:"decidedBy,omitempty"`
	DecidedAt      string `json:"decidedAt,omitempty"`
	DecisionReason string `json:"decisionReason,omitempty"`
}

type BillingSettlementEventView struct {
	ID         string `json:"id"`
	Period     string `json:"period"`
	Action     string `json:"action"`
	ActorID    string `json:"actorId"`
	Reason     string `json:"reason"`
	OccurredAt string `json:"occurredAt"`
}

type BillingExportJobView struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	Period           string `json:"period,omitempty"`
	BaseSnapshotID   string `json:"baseSnapshotId,omitempty"`
	TargetSnapshotID string `json:"targetSnapshotId,omitempty"`
	Status           string `json:"status"`
	Attempts         int    `json:"attempts"`
	FileName         string `json:"fileName,omitempty"`
	Error            string `json:"error,omitempty"`
	CreatedBy        string `json:"createdBy"`
	CreatedAt        string `json:"createdAt"`
	CompletedAt      string `json:"completedAt,omitempty"`
	Content          string `json:"-"`
}

type BillingDiffEntry struct {
	RequestID      string   `json:"requestId"`
	ProjectID      string   `json:"projectId,omitempty"`
	LogicalModel   string   `json:"logicalModel"`
	Change         string   `json:"change"`
	BaseBilled     float64  `json:"baseBilled"`
	TargetBilled   float64  `json:"targetBilled"`
	BaseCost       *float64 `json:"baseCost,omitempty"`
	TargetCost     *float64 `json:"targetCost,omitempty"`
	BaseMargin     *float64 `json:"baseMargin,omitempty"`
	TargetMargin   *float64 `json:"targetMargin,omitempty"`
	BaseCurrency   string   `json:"baseCurrency,omitempty"`
	TargetCurrency string   `json:"targetCurrency,omitempty"`
}

type BillingSnapshotDiffView struct {
	BaseSnapshotID   string             `json:"baseSnapshotId"`
	TargetSnapshotID string             `json:"targetSnapshotId"`
	Currency         string             `json:"currency"`
	Added            int                `json:"added"`
	Removed          int                `json:"removed"`
	Changed          int                `json:"changed"`
	Entries          []BillingDiffEntry `json:"entries"`
}

type ProfitabilityView struct {
	Source           string             `json:"source"`
	SnapshotID       string             `json:"snapshotId,omitempty"`
	Period           string             `json:"period,omitempty"`
	Currency         string             `json:"currency"`
	Requests         int64              `json:"requests"`
	PricedRequests   int64              `json:"pricedRequests"`
	UnpricedRequests int64              `json:"unpricedRequests"`
	Billed           float64            `json:"billed"`
	Cost             float64            `json:"cost"`
	GrossMargin      float64            `json:"grossMargin"`
	MarginRate       float64            `json:"marginRate"`
	PricingVersion   string             `json:"pricingVersion"`
	ByProject        []ProfitabilityRow `json:"byProject"`
	ByModel          []ProfitabilityRow `json:"byModel"`
}

type PricingVersionView struct {
	ID            string            `json:"id"`
	Kind          string            `json:"kind"`
	Version       int               `json:"version"`
	Status        string            `json:"status"`
	Currency      string            `json:"currency"`
	Rates         []PricingRateView `json:"rates"`
	CreatedAt     time.Time         `json:"createdAt"`
	EffectiveFrom time.Time         `json:"effectiveFrom,omitempty"`
	EffectiveTo   *time.Time        `json:"effectiveTo,omitempty"`
	CreatedBy     string            `json:"createdBy"`
}

type PricingVersionInput struct {
	Kind     string            `json:"kind"`
	Currency string            `json:"currency"`
	Rates    []PricingRateView `json:"rates"`
}

type PricingPreviewView struct {
	LogicalModel     string  `json:"logicalModel"`
	UpstreamModel    string  `json:"upstreamModel"`
	Currency         string  `json:"currency"`
	PricingVersion   string  `json:"pricingVersion"`
	Cost             float64 `json:"cost"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
}

type FinOpsView struct {
	Currency        string  `json:"currency"`
	Requests        int64   `json:"requests"`
	InputTokens     int64   `json:"inputTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	Spend           float64 `json:"spend"`
	RetryCost       float64 `json:"retryCost"`
	FallbackCost    float64 `json:"fallbackCost"`
	CacheHits       int64   `json:"cacheHits"`
	SemanticHits    int64   `json:"semanticHits"`
	CacheHitRate    float64 `json:"cacheHitRate"`
	SemanticHitRate float64 `json:"semanticHitRate"`
	// SavedTokens is the would-be provider token load avoided by exact and
	// semantic cache hits in the ledger window.
	SavedTokens int64 `json:"savedTokens"`
	// CacheSavings is an avoidable-cost estimate (USD) for the subset of saved
	// tokens that resolves to one reference-priced upstream model.
	CacheSavings        float64 `json:"cacheSavings"`
	PricedSavedTokens   int64   `json:"pricedSavedTokens"`
	UnpricedSavedTokens int64   `json:"unpricedSavedTokens"`
	EstimateVersion     string  `json:"estimateVersion"`

	ByProject       []FinOpsProjectRow     `json:"byProject"`
	ByModel         []FinOpsModelRow       `json:"byModel"`
	Recommendations []FinOpsRecommendation `json:"recommendations"`
}

type RecommendationView struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	Explanation string         `json:"explanation"`
	Change      map[string]any `json:"change"`
	Metric      string         `json:"metric"`
	Samples     int64          `json:"samples"`
	From        time.Time      `json:"from"`
	To          time.Time      `json:"to"`
	CreatedAt   time.Time      `json:"createdAt"`
	Acceptable  bool           `json:"acceptable"`
}

type HealthView struct {
	Providers []ProviderHealth `json:"providers"`
	Circuits  []CircuitHealth  `json:"circuits"`
	Ready     bool             `json:"ready"`
	Drift     string           `json:"drift"`
}

// AlertView is the alert inbox payload.
type AlertView struct {
	ID       string            `json:"id"`
	RuleID   string            `json:"ruleId"`
	Severity string            `json:"severity"`
	Status   string            `json:"status"`
	Message  string            `json:"message"`
	FiredAt  time.Time         `json:"firedAt"`
	Evidence map[string]string `json:"evidence"`
}

// RuleView is one typed alert rule.
type RuleView struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	RuleType  string  `json:"ruleType"`
	Metric    string  `json:"metric"`
	Operator  string  `json:"operator"`
	Threshold float64 `json:"threshold"`
	Severity  string  `json:"severity"`
	Enabled   bool    `json:"enabled"`
}

// NotificationTargetView is one severity-routed webhook delivery target.
type NotificationTargetView struct {
	URL         string `json:"url"`
	MinSeverity string `json:"minSeverity"` // low|medium|high|critical
}

// NotificationSettingsView is the tenant alert-notification configuration.
type NotificationSettingsView struct {
	WebhookURL      string                   `json:"webhookUrl"`
	Targets         []NotificationTargetView `json:"targets,omitempty"`
	DedupSeconds    int                      `json:"dedupSeconds,omitempty"`
	Enabled         bool                     `json:"enabled"`
	RequiresRestart bool                     `json:"requiresRestart"`
	UpdatedAt       time.Time                `json:"updatedAt,omitempty"`
}

type NotificationSettingsInput struct {
	WebhookURL   string                   `json:"webhookUrl"`
	Targets      []NotificationTargetView `json:"targets,omitempty"`
	DedupSeconds int                      `json:"dedupSeconds,omitempty"`
	Enabled      bool                     `json:"enabled"`
}

// LiveEvent is a summary-only request tail event (never a body).
type LiveEvent struct {
	RequestID    string `json:"requestId"`
	Outcome      string `json:"outcome"`
	DeploymentID string `json:"deploymentId"`
	LatencyMS    int64  `json:"latencyMS"`
}

// MeView is the backend-reported tenant identity; the handler enriches it
// with session-derived fields before serializing.
type MeView struct {
	TenantID string   `json:"tenantId"`
	Scopes   []string `json:"scopes"`
}

// AuditRecord aliases the observability domain type; the Console API returns
// audit trail entries verbatim.
type AuditRecord = audit.Record

type FinOpsProjectRow struct {
	ProjectID           string  `json:"projectId"`
	ProjectName         string  `json:"projectName"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"inputTokens"`
	OutputTokens        int64   `json:"outputTokens"`
	Spend               float64 `json:"spend"`
	CacheHits           int64   `json:"cacheHits"`
	SemanticHits        int64   `json:"semanticHits"`
	CacheHitRate        float64 `json:"cacheHitRate"`
	SavedTokens         int64   `json:"savedTokens"`
	PricedSavedTokens   int64   `json:"pricedSavedTokens"`
	UnpricedSavedTokens int64   `json:"unpricedSavedTokens"`
	CacheSavings        float64 `json:"cacheSavings"`
}

type FinOpsModelRow struct {
	LogicalModel        string  `json:"logicalModel"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"inputTokens"`
	OutputTokens        int64   `json:"outputTokens"`
	Spend               float64 `json:"spend"`
	RetryCount          int     `json:"retryCount"`
	FallbackCount       int     `json:"fallbackCount"`
	SavedTokens         int64   `json:"savedTokens"`
	CacheHits           int64   `json:"cacheHits"`
	SemanticHits        int64   `json:"semanticHits"`
	CacheHitRate        float64 `json:"cacheHitRate"`
	PricedSavedTokens   int64   `json:"pricedSavedTokens"`
	UnpricedSavedTokens int64   `json:"unpricedSavedTokens"`
	CacheSavings        float64 `json:"cacheSavings"`
}

type FinOpsRecommendation struct {
	Kind         string         `json:"kind"`
	Title        string         `json:"title"`
	Detail       string         `json:"detail"`
	Impact       float64        `json:"impact,omitempty"`
	DetailKey    string         `json:"detailKey,omitempty"`
	DetailParams map[string]any `json:"detailParams,omitempty"`
}

// HealthView is the health & circuits surface payload.
type ProviderHealth struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Healthy bool   `json:"healthy"`
	Reason  string `json:"reason"`
}

type CircuitHealth struct {
	DeploymentID string `json:"deploymentId"`
	CredentialID string `json:"credentialId"`
	State        string `json:"state"`
}
