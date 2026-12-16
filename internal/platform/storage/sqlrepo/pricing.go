package sqlrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/F31/liteAIG/internal/finops/pricing"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/google/uuid"
)

type PricingStore struct{ db DBTX }

func NewPricingStore(db DBTX) *PricingStore { return &PricingStore{db: db} }

func (p *PricingStore) ListVersions(ctx context.Context, scope tenancy.TenantScope, kind string) ([]pricing.VersionRecord, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, `
SELECT id, tenant_id, kind, version, status, currency, rates_json, created_at, effective_from, effective_to, created_by
FROM pricing_versions WHERE tenant_id = $1 AND kind = $2 ORDER BY version DESC`, scope.TenantID, kind)
	if err != nil {
		return nil, fmt.Errorf("list pricing versions: %w", err)
	}
	defer rows.Close()
	var result []pricing.VersionRecord
	for rows.Next() {
		var record pricing.VersionRecord
		var rates string
		var created, effectiveFrom, effectiveTo nullableDatabaseTime
		if err := rows.Scan(&record.ID, &record.TenantID, &record.Kind, &record.Version, &record.Status, &record.Currency, &rates, &created, &effectiveFrom, &effectiveTo, &record.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan pricing version: %w", err)
		}
		if err := json.Unmarshal([]byte(rates), &record.Rates); err != nil {
			return nil, fmt.Errorf("decode pricing rates: %w", err)
		}
		record.CreatedAt = created.Time
		if effectiveFrom.Valid {
			record.EffectiveFrom = effectiveFrom.Time
		}
		if effectiveTo.Valid {
			value := effectiveTo.Time
			record.EffectiveTo = &value
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

func (p *PricingStore) ActiveVersion(ctx context.Context, scope tenancy.TenantScope, kind string) (*pricing.VersionRecord, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var record pricing.VersionRecord
	var rates string
	var created, effectiveFrom, effectiveTo nullableDatabaseTime
	err := p.db.QueryRowContext(ctx, `
SELECT id, tenant_id, kind, version, status, currency, rates_json, created_at, effective_from, effective_to, created_by
FROM pricing_versions WHERE tenant_id = $1 AND kind = $2 AND status = 'active'
ORDER BY version DESC LIMIT 1`, scope.TenantID, kind).Scan(
		&record.ID, &record.TenantID, &record.Kind, &record.Version, &record.Status,
		&record.Currency, &rates, &created, &effectiveFrom, &effectiveTo, &record.CreatedBy,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("active pricing version: %w", err)
	}
	if err := json.Unmarshal([]byte(rates), &record.Rates); err != nil {
		return nil, fmt.Errorf("decode pricing rates: %w", err)
	}
	record.CreatedAt = created.Time
	if effectiveFrom.Valid {
		record.EffectiveFrom = effectiveFrom.Time
	}
	if effectiveTo.Valid {
		value := effectiveTo.Time
		record.EffectiveTo = &value
	}
	return &record, nil
}

func (p *PricingStore) CreateVersion(ctx context.Context, scope tenancy.TenantScope, record pricing.VersionRecord) (pricing.VersionRecord, error) {
	if err := scope.Validate(); err != nil {
		return pricing.VersionRecord{}, err
	}
	if record.Kind != "reference" && record.Kind != "procurement" && record.Kind != "selling" {
		return pricing.VersionRecord{}, errors.New("invalid pricing kind")
	}
	if record.Currency == "" {
		return pricing.VersionRecord{}, errors.New("pricing currency is required")
	}
	rates, err := json.Marshal(record.Rates)
	if err != nil {
		return pricing.VersionRecord{}, err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return pricing.VersionRecord{}, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM pricing_versions WHERE tenant_id=$1 AND kind=$2`, scope.TenantID, record.Kind).Scan(&record.Version); err != nil {
		return pricing.VersionRecord{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE pricing_versions SET status='archived', effective_to=$3 WHERE tenant_id=$1 AND kind=$2 AND status='active'`, scope.TenantID, record.Kind, now); err != nil {
		return pricing.VersionRecord{}, err
	}
	record.TenantID = scope.TenantID
	record.Status = "active"
	record.CreatedAt = now
	record.EffectiveFrom = now
	record.EffectiveTo = nil
	_, err = tx.ExecContext(ctx, `
INSERT INTO pricing_versions(id, tenant_id, kind, version, status, currency, rates_json, created_at, effective_from, effective_to, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		record.ID, record.TenantID, record.Kind, record.Version, record.Status, record.Currency, string(rates), record.CreatedAt, record.EffectiveFrom, nil, record.CreatedBy)
	if err != nil {
		return pricing.VersionRecord{}, fmt.Errorf("insert pricing version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return pricing.VersionRecord{}, err
	}
	return record, nil
}

func (p *PricingStore) ListProjectPriceOverrides(ctx context.Context, scope tenancy.TenantScope, projectID string) ([]pricing.ProjectPriceOverride, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, `
SELECT tenant_id, project_id, logical_model, currency, input_per_million, output_per_million,
       cache_read_per_million, cache_write_per_million, created_at, updated_at
FROM project_price_overrides WHERE tenant_id=$1 AND project_id=$2 ORDER BY logical_model`, scope.TenantID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project price overrides: %w", err)
	}
	defer rows.Close()
	var result []pricing.ProjectPriceOverride
	for rows.Next() {
		var item pricing.ProjectPriceOverride
		var created, updated databaseTime
		if err := rows.Scan(&item.TenantID, &item.ProjectID, &item.LogicalModel, &item.Currency, &item.InputPerMillion, &item.OutputPerMillion, &item.CacheReadPerMillion, &item.CacheWritePerMillion, &created, &updated); err != nil {
			return nil, fmt.Errorf("scan project price override: %w", err)
		}
		item.CreatedAt, item.UpdatedAt = created.Time, updated.Time
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *PricingStore) UpsertProjectPriceOverride(ctx context.Context, scope tenancy.TenantScope, item pricing.ProjectPriceOverride) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if item.TenantID != scope.TenantID {
		return tenancy.ErrScopeMismatch
	}
	if item.ProjectID == "" || item.LogicalModel == "" || item.Currency == "" {
		return errors.New("project, logical model and currency are required")
	}
	_, err := p.db.ExecContext(ctx, `
INSERT INTO project_price_overrides(tenant_id, project_id, logical_model, currency, input_per_million, output_per_million, cache_read_per_million, cache_write_per_million, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (tenant_id, project_id, logical_model) DO UPDATE SET
  currency=excluded.currency, input_per_million=excluded.input_per_million,
  output_per_million=excluded.output_per_million, cache_read_per_million=excluded.cache_read_per_million,
  cache_write_per_million=excluded.cache_write_per_million, updated_at=excluded.updated_at`,
		item.TenantID, item.ProjectID, item.LogicalModel, item.Currency, item.InputPerMillion, item.OutputPerMillion, item.CacheReadPerMillion, item.CacheWritePerMillion, item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert project price override: %w", err)
	}
	return nil
}

func (p *PricingStore) RemoveProjectPriceOverride(ctx context.Context, scope tenancy.TenantScope, projectID, logicalModel string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := p.db.ExecContext(ctx, `DELETE FROM project_price_overrides WHERE tenant_id=$1 AND project_id=$2 AND logical_model=$3`, scope.TenantID, projectID, logicalModel)
	if err != nil {
		return fmt.Errorf("remove project price override: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return tenancy.ErrNotFound
	}
	return nil
}

func (p *PricingStore) ActivateVersion(ctx context.Context, scope tenancy.TenantScope, kind, id string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM pricing_versions WHERE tenant_id=$1 AND kind=$2 AND id=$3`, scope.TenantID, kind, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return sql.ErrNoRows
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE pricing_versions SET status='archived', effective_to=$4 WHERE tenant_id=$1 AND kind=$2 AND status='active' AND id<>$3`, scope.TenantID, kind, id, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pricing_versions SET status='active', effective_from=$4, effective_to=NULL WHERE tenant_id=$1 AND kind=$2 AND id=$3`, scope.TenantID, kind, id, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *PricingStore) CreateBillingSnapshot(ctx context.Context, scope tenancy.TenantScope, period, actorID string, entries []pricing.LedgerEntry) (int, error) {
	if err := scope.Validate(); err != nil {
		return 0, err
	}
	if period == "" {
		return 0, errors.New("billing period is required")
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM billing_periods WHERE tenant_id=$1 AND period=$2`, scope.TenantID, period).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if status == "locked" {
		return 0, pricing.ErrBillingPeriodLocked
	}
	if err := writeBillingSnapshot(ctx, tx, scope, period, actorID, entries); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(entries), nil
}

// SettleBillingPeriod atomically claims an open period and writes its final
// snapshot. The conditional status update makes concurrent settlement attempts
// idempotent: exactly one writer sees rows affected.
func (p *PricingStore) SettleBillingPeriod(ctx context.Context, scope tenancy.TenantScope, period, actorID string, entries []pricing.LedgerEntry) (int, error) {
	if err := scope.Validate(); err != nil {
		return 0, err
	}
	if period == "" {
		return 0, errors.New("billing period is required")
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_periods(tenant_id, period, status) VALUES ($1,$2,'open') ON CONFLICT (tenant_id, period) DO NOTHING`, scope.TenantID, period); err != nil {
		return 0, fmt.Errorf("open billing period: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE billing_periods SET status='locked', locked_at=$3, locked_by=$4 WHERE tenant_id=$1 AND period=$2 AND status='open'`, scope.TenantID, period, now, actorID)
	if err != nil {
		return 0, fmt.Errorf("claim billing period: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, nil
	}
	if err := writeBillingSnapshot(ctx, tx, scope, period, actorID, entries); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(entries), nil
}

// ReopenBillingPeriod returns a locked period to open while preserving all
// immutable snapshots already written for it. Automatic settlement is disabled
// until an operator closes it manually.
func (p *PricingStore) ReopenBillingPeriod(ctx context.Context, scope tenancy.TenantScope, period, actorID string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := p.db.ExecContext(ctx, `UPDATE billing_periods SET status='open', locked_at=NULL, locked_by=NULL, auto_close=FALSE WHERE tenant_id=$1 AND period=$2 AND status='locked'`, scope.TenantID, period)
	if err != nil {
		return fmt.Errorf("reopen billing period: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return pricing.ErrBillingPeriodNotLocked
	}
	return nil
}

func writeBillingSnapshot(ctx context.Context, tx *sql.Tx, scope tenancy.TenantScope, period, actorID string, entries []pricing.LedgerEntry) error {
	snapshotID := uuid.NewString()
	now := time.Now().UTC()
	totalBilled := 0.0
	currency := "USD"
	for _, entry := range entries {
		if entry.TenantID != scope.TenantID {
			return tenancy.ErrScopeMismatch
		}
		totalBilled += entry.BilledAmount
		currency = entry.Currency
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_snapshots(id, tenant_id, period, created_at, created_by, entry_count, total_billed, currency) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, snapshotID, scope.TenantID, period, now, actorID, len(entries), totalBilled, currency); err != nil {
		return fmt.Errorf("insert billing snapshot: %w", err)
	}
	for _, entry := range entries {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO billing_ledger_entries(tenant_id, snapshot_id, request_id, project_id, logical_model, billed_amount, currency, provider_cost, gross_margin, pricing_version, pricing_source, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			scope.TenantID, snapshotID, entry.RequestID, nullString(entry.ProjectID), entry.LogicalModel, entry.BilledAmount, entry.Currency, entry.ProviderCost, entry.GrossMargin, entry.PricingVersion, entry.PricingSource, now); err != nil {
			return fmt.Errorf("insert billing ledger entry: %w", err)
		}
	}
	return nil
}

func (p *PricingStore) LatestBillingSnapshot(ctx context.Context, scope tenancy.TenantScope) (*pricing.BillingSnapshot, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var item pricing.BillingSnapshot
	var created databaseTime
	err := p.db.QueryRowContext(ctx, `
SELECT id, tenant_id, period, created_at, created_by, entry_count, total_billed, currency
FROM billing_snapshots WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 1`, scope.TenantID).Scan(
		&item.ID, &item.TenantID, &item.Period, &created, &item.CreatedBy, &item.EntryCount, &item.TotalBilled, &item.Currency,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("latest billing snapshot: %w", err)
	}
	item.CreatedAt = created.Time
	return &item, nil
}

func (p *PricingStore) ListBillingEntries(ctx context.Context, scope tenancy.TenantScope, snapshotID string) ([]pricing.LedgerEntry, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, `
SELECT request_id, tenant_id, project_id, logical_model, billed_amount, currency, provider_cost, gross_margin, pricing_version, pricing_source, created_at
FROM billing_ledger_entries WHERE tenant_id=$1 AND snapshot_id=$2 ORDER BY request_id`, scope.TenantID, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list billing entries: %w", err)
	}
	defer rows.Close()
	var result []pricing.LedgerEntry
	for rows.Next() {
		var item pricing.LedgerEntry
		var projectID sql.NullString
		var providerCost, grossMargin sql.NullFloat64
		var created databaseTime
		if err := rows.Scan(&item.RequestID, &item.TenantID, &projectID, &item.LogicalModel, &item.BilledAmount, &item.Currency, &providerCost, &grossMargin, &item.PricingVersion, &item.PricingSource, &created); err != nil {
			return nil, fmt.Errorf("scan billing entry: %w", err)
		}
		item.ProjectID = projectID.String
		if providerCost.Valid {
			value := providerCost.Float64
			item.ProviderCost = &value
		}
		if grossMargin.Valid {
			value := grossMargin.Float64
			item.GrossMargin = &value
		}
		item.CreatedAt = created.Time
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *PricingStore) GetBillingSnapshot(ctx context.Context, scope tenancy.TenantScope, id string) (*pricing.BillingSnapshot, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var item pricing.BillingSnapshot
	var created databaseTime
	err := p.db.QueryRowContext(ctx, `
SELECT id, tenant_id, period, created_at, created_by, entry_count, total_billed, currency
FROM billing_snapshots WHERE tenant_id=$1 AND id=$2`, scope.TenantID, id).Scan(
		&item.ID, &item.TenantID, &item.Period, &created, &item.CreatedBy, &item.EntryCount, &item.TotalBilled, &item.Currency,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get billing snapshot: %w", err)
	}
	item.CreatedAt = created.Time
	return &item, nil
}

func (p *PricingStore) ListBillingSnapshots(ctx context.Context, scope tenancy.TenantScope, period string) ([]pricing.BillingSnapshot, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	query := `SELECT id, tenant_id, period, created_at, created_by, entry_count, total_billed, currency FROM billing_snapshots WHERE tenant_id=$1`
	args := []any{scope.TenantID}
	if period != "" {
		query += ` AND period=$2`
		args = append(args, period)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list billing snapshots: %w", err)
	}
	defer rows.Close()
	var result []pricing.BillingSnapshot
	for rows.Next() {
		var item pricing.BillingSnapshot
		var created databaseTime
		if err := rows.Scan(&item.ID, &item.TenantID, &item.Period, &created, &item.CreatedBy, &item.EntryCount, &item.TotalBilled, &item.Currency); err != nil {
			return nil, fmt.Errorf("scan billing snapshot: %w", err)
		}
		item.CreatedAt = created.Time
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *PricingStore) ListBillingPeriods(ctx context.Context, scope tenancy.TenantScope) ([]pricing.BillingPeriod, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, `
WITH periods AS (
  SELECT period FROM billing_snapshots WHERE tenant_id=$1
  UNION
  SELECT period FROM billing_periods WHERE tenant_id=$1
)
SELECT p.period, COALESCE(bp.status,'open'), bp.locked_at, COALESCE(bp.locked_by,''), COUNT(s.id), COALESCE((SELECT id FROM billing_snapshots latest WHERE latest.tenant_id=$1 AND latest.period=p.period ORDER BY latest.created_at DESC LIMIT 1),''), COALESCE(bp.auto_close, TRUE)
FROM periods p
LEFT JOIN billing_periods bp ON bp.tenant_id=$1 AND bp.period=p.period
LEFT JOIN billing_snapshots s ON s.tenant_id=$1 AND s.period=p.period
GROUP BY p.period, bp.status, bp.locked_at, bp.locked_by, bp.auto_close
ORDER BY p.period DESC`, scope.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list billing periods: %w", err)
	}
	defer rows.Close()
	var result []pricing.BillingPeriod
	for rows.Next() {
		var item pricing.BillingPeriod
		var lockedAt nullableDatabaseTime
		if err := rows.Scan(&item.Period, &item.Status, &lockedAt, &item.LockedBy, &item.SnapshotCount, &item.LatestSnapshotID, &item.AutoClose); err != nil {
			return nil, fmt.Errorf("scan billing period: %w", err)
		}
		if lockedAt.Valid {
			value := lockedAt.Time
			item.LockedAt = &value
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
