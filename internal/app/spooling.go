package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/tenancy"
)

// spoolAccounting routes accounting finalization per the tenant's compiled
// spool policy: tenants without a spool policy write straight to the
// authoritative store; hard/soft tenants append to the durable spool and a
// background flusher ingests into the authoritative store (at-least-once,
// idempotent by request id). In soft mode spool pressure never fails the
// request; the accounting event degrades instead.
type spoolAccounting struct {
	direct      accounting.Repository
	spool       accounting.Spool
	registry    *runtime.ActiveRegistry
	pressure    *accounting.SpoolPressureReporter
	defaultMode string
}

func newSpoolAccounting(direct accounting.Repository, spoolHandle accounting.Spool, registry *runtime.ActiveRegistry, pressure *accounting.SpoolPressureReporter, defaultMode string) *spoolAccounting {
	return &spoolAccounting{direct: direct, spool: spoolHandle, registry: registry, pressure: pressure, defaultMode: defaultMode}
}

func (r *spoolAccounting) spoolPolicyFor(facts accounting.Facts) (accounting.SpoolPolicy, bool) {
	if snapshot, ok := r.registry.TenantByID(facts.TenantID); ok {
		policy := snapshot.SpoolPolicy()
		if policy.Mode == "hard" || policy.Mode == "soft" {
			return accounting.SpoolPolicy{
				Mode:              policy.Mode,
				WarnThreshold:     policy.WarnThreshold,
				CriticalThreshold: policy.CriticalThreshold,
				HardThreshold:     policy.HardThreshold,
				QuotaBytes:        policy.QuotaBytes,
			}, true
		}
	}
	switch r.defaultMode {
	case "hard", "soft":
		return accounting.SpoolPolicy{Mode: r.defaultMode, WarnThreshold: 0.7, CriticalThreshold: 0.9, HardThreshold: 1.0}, true
	default:
		return accounting.SpoolPolicy{}, false
	}
}

func (r *spoolAccounting) Finalize(ctx context.Context, facts accounting.Facts) (bool, error) {
	spoolPolicy, ok := r.spoolPolicyFor(facts)
	if !ok {
		return r.direct.Finalize(ctx, facts)
	}
	repo := accounting.NewSpoolRepository(r.spool, spoolPolicy)
	created, err := repo.Finalize(ctx, facts)
	if r.pressure != nil {
		r.pressure.Record(ctx, facts, spoolPolicy)
	}
	if err != nil && spoolPolicy.Mode == "soft" && (errors.Is(err, accounting.ErrSpoolUnavailable) || errors.Is(err, accounting.ErrSpoolFull)) {
		if r.pressure != nil {
			r.pressure.Failure(ctx, facts, err)
		}
		return false, nil
	}
	return created, err
}

func (r *spoolAccounting) GetRequest(ctx context.Context, scope tenancy.TenantScope, id string) (*accounting.RequestRecord, error) {
	return r.direct.GetRequest(ctx, scope, id)
}

func (r *spoolAccounting) ListRequests(ctx context.Context, scope tenancy.TenantScope, limit int) ([]accounting.RequestRecord, error) {
	return r.direct.ListRequests(ctx, scope, limit)
}

func (r *spoolAccounting) ListRequestsForPeriod(ctx context.Context, scope tenancy.TenantScope, period string, limit int) ([]accounting.RequestRecord, error) {
	if lister, ok := r.direct.(interface {
		ListRequestsForPeriod(context.Context, tenancy.TenantScope, string, int) ([]accounting.RequestRecord, error)
	}); ok {
		return lister.ListRequestsForPeriod(ctx, scope, period, limit)
	}
	return r.direct.ListRequests(ctx, scope, limit)
}

func (r *spoolAccounting) GetUsage(ctx context.Context, scope tenancy.TenantScope, requestID string) (*accounting.UsageRecord, error) {
	return r.direct.GetUsage(ctx, scope, requestID)
}

var _ accounting.Repository = (*spoolAccounting)(nil)

// liteDataPath resolves the on-disk database path from a file: SQLite DSN.
// In-memory databases have no durable spool location and report ok=false.
func liteDataPath(dsn string) (string, bool) {
	path := strings.TrimSpace(dsn)
	if !strings.HasPrefix(path, "file:") {
		return "", false
	}
	path = strings.TrimPrefix(path, "file:")
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	if path == "" || path == ":memory:" || strings.Contains(dsn, "mode=memory") {
		return "", false
	}
	return path, true
}

// spoolDrainTimeout bounds the final spool flush on shutdown.
const spoolDrainTimeout = 10 * time.Second

func normalizeAccountingSpoolDefaultMode(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "direct":
		return "direct", nil
	case "soft":
		return "soft", nil
	case "hard":
		return "hard", nil
	default:
		return "", errors.New("accounting spool default mode must be direct, soft, or hard")
	}
}

// accountingSpoolLocation resolves the durable accounting WAL directory.
// An explicit override enables the spool for Postgres/remote databases too;
// otherwise file-backed SQLite locates it beside the database file.
func accountingSpoolLocation(dsn, override string) (string, bool) {
	if value := strings.TrimSpace(override); value != "" {
		return filepath.Clean(value), true
	}
	dbPath, ok := liteDataPath(dsn)
	if !ok {
		return "", false
	}
	return filepath.Join(filepath.Dir(dbPath), "liteaig-spool", "accounting"), true
}
