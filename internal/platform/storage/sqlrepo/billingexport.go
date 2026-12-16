package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/F31/liteAIG/internal/finops/pricing"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/google/uuid"
)

func (p *PricingStore) CreateBillingExportJob(ctx context.Context, scope tenancy.TenantScope, kind, period, baseSnapshotID, targetSnapshotID, actorID string) (pricing.BillingExportJob, error) {
	if err := scope.Validate(); err != nil {
		return pricing.BillingExportJob{}, err
	}
	if kind != "settlement_events" && kind != "snapshot_diff" {
		return pricing.BillingExportJob{}, errors.New("unsupported billing export kind")
	}
	if kind == "snapshot_diff" && (baseSnapshotID == "" || targetSnapshotID == "" || baseSnapshotID == targetSnapshotID) {
		return pricing.BillingExportJob{}, errors.New("two different snapshots are required")
	}
	now := time.Now().UTC()
	item := pricing.BillingExportJob{ID: uuid.NewString(), TenantID: scope.TenantID, Kind: kind, Period: period, BaseSnapshotID: baseSnapshotID, TargetSnapshotID: targetSnapshotID, Status: "queued", CreatedBy: actorID, CreatedAt: now}
	_, err := p.db.ExecContext(ctx, `INSERT INTO billing_export_jobs(id, tenant_id, kind, period, base_snapshot_id, target_snapshot_id, status, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,'queued',$7,$8)`, item.ID, scope.TenantID, kind, period, baseSnapshotID, targetSnapshotID, actorID, now)
	if err != nil {
		return pricing.BillingExportJob{}, fmt.Errorf("create billing export job: %w", err)
	}
	return item, nil
}

func (p *PricingStore) ListBillingExportJobs(ctx context.Context, scope tenancy.TenantScope, limit int) ([]pricing.BillingExportJob, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id, tenant_id, kind, period, base_snapshot_id, target_snapshot_id, status, attempts, revoked, file_name, error, created_by, created_at, completed_at FROM billing_export_jobs WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, scope.TenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("list billing export jobs: %w", err)
	}
	defer rows.Close()
	var result []pricing.BillingExportJob
	for rows.Next() {
		var item pricing.BillingExportJob
		var created databaseTime
		var completed nullableDatabaseTime
		if err := rows.Scan(&item.ID, &item.TenantID, &item.Kind, &item.Period, &item.BaseSnapshotID, &item.TargetSnapshotID, &item.Status, &item.Attempts, &item.Revoked, &item.FileName, &item.Error, &item.CreatedBy, &created, &completed); err != nil {
			return nil, fmt.Errorf("scan billing export job: %w", err)
		}
		item.CreatedAt = created.Time
		if completed.Valid {
			value := completed.Time
			item.CompletedAt = &value
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *PricingStore) GetBillingExportJob(ctx context.Context, scope tenancy.TenantScope, id string) (*pricing.BillingExportJob, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var item pricing.BillingExportJob
	var created databaseTime
	var completed nullableDatabaseTime
	err := p.db.QueryRowContext(ctx, `SELECT id, tenant_id, kind, period, base_snapshot_id, target_snapshot_id, status, attempts, revoked, file_name, content, error, created_by, created_at, completed_at FROM billing_export_jobs WHERE tenant_id=$1 AND id=$2`, scope.TenantID, id).Scan(&item.ID, &item.TenantID, &item.Kind, &item.Period, &item.BaseSnapshotID, &item.TargetSnapshotID, &item.Status, &item.Attempts, &item.Revoked, &item.FileName, &item.Content, &item.Error, &item.CreatedBy, &created, &completed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, pricing.ErrBillingExportJobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get billing export job: %w", err)
	}
	item.CreatedAt = created.Time
	if completed.Valid {
		value := completed.Time
		item.CompletedAt = &value
	}
	return &item, nil
}

func (p *PricingStore) ClaimBillingExportJob(ctx context.Context, scope tenancy.TenantScope, id string) (bool, error) {
	if err := scope.Validate(); err != nil {
		return false, err
	}
	result, err := p.db.ExecContext(ctx, `UPDATE billing_export_jobs SET status='running', attempts=attempts+1, started_at=$3 WHERE tenant_id=$1 AND id=$2 AND status='queued'`, scope.TenantID, id, time.Now().UTC())
	if err != nil {
		return false, fmt.Errorf("claim billing export job: %w", err)
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

func (p *PricingStore) RequeueBillingExportJobs(ctx context.Context, scope tenancy.TenantScope, maxAttempts int) (int, error) {
	if err := scope.Validate(); err != nil {
		return 0, err
	}
	result, err := p.db.ExecContext(ctx, `UPDATE billing_export_jobs SET status='queued', error='' WHERE tenant_id=$1 AND status='failed' AND attempts < $2`, scope.TenantID, maxAttempts)
	if err != nil {
		return 0, fmt.Errorf("requeue billing export jobs: %w", err)
	}
	affected, err := result.RowsAffected()
	return int(affected), err
}

func (p *PricingStore) RevokeBillingExportJob(ctx context.Context, scope tenancy.TenantScope, id string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := p.db.ExecContext(ctx, `UPDATE billing_export_jobs SET revoked=TRUE WHERE tenant_id=$1 AND id=$2`, scope.TenantID, id)
	if err != nil {
		return fmt.Errorf("revoke billing export job: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return pricing.ErrBillingExportJobNotFound
	}
	return nil
}

func (p *PricingStore) CompleteBillingExportJob(ctx context.Context, scope tenancy.TenantScope, id, status, fileName, content, errorMessage string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if status != "completed" && status != "failed" {
		return errors.New("billing export job must complete or fail")
	}
	_, err := p.db.ExecContext(ctx, `UPDATE billing_export_jobs SET status=$3, file_name=$4, content=$5, error=$6, completed_at=$7 WHERE tenant_id=$1 AND id=$2`, scope.TenantID, id, status, fileName, content, errorMessage, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("complete billing export job: %w", err)
	}
	return nil
}
