package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/F31/liteAIG/internal/finops/pricing"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/google/uuid"
)

func (p *PricingStore) RequestBillingSettlement(ctx context.Context, scope tenancy.TenantScope, period, actorID, reason string) (pricing.BillingSettlementRequest, error) {
	if err := scope.Validate(); err != nil {
		return pricing.BillingSettlementRequest{}, err
	}
	if period == "" || strings.TrimSpace(reason) == "" {
		return pricing.BillingSettlementRequest{}, errors.New("billing period and reason are required")
	}
	now := time.Now().UTC()
	reason = strings.TrimSpace(reason)
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return pricing.BillingSettlementRequest{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO billing_settlement_requests(tenant_id, period, status, requested_by, requested_at, request_reason)
VALUES ($1,$2,'pending',$3,$4,$5)
ON CONFLICT (tenant_id, period) DO UPDATE SET
  status='pending', requested_by=excluded.requested_by, requested_at=excluded.requested_at,
  request_reason=excluded.request_reason, decided_by=NULL, decided_at=NULL, decision_reason=NULL`,
		scope.TenantID, period, actorID, now, reason); err != nil {
		return pricing.BillingSettlementRequest{}, fmt.Errorf("request billing settlement: %w", err)
	}
	if err := appendSettlementEvent(ctx, tx, scope.TenantID, period, "requested", actorID, reason, now); err != nil {
		return pricing.BillingSettlementRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return pricing.BillingSettlementRequest{}, err
	}
	return pricing.BillingSettlementRequest{TenantID: scope.TenantID, Period: period, Status: "pending", RequestedBy: actorID, RequestedAt: now, RequestReason: reason}, nil
}

func (p *PricingStore) GetBillingSettlementRequest(ctx context.Context, scope tenancy.TenantScope, period string) (*pricing.BillingSettlementRequest, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var item pricing.BillingSettlementRequest
	var requestedAt databaseTime
	var decidedAt nullableDatabaseTime
	var decidedBy, decisionReason sql.NullString
	err := p.db.QueryRowContext(ctx, `
SELECT tenant_id, period, status, requested_by, requested_at, request_reason, decided_by, decided_at, decision_reason
FROM billing_settlement_requests WHERE tenant_id=$1 AND period=$2`, scope.TenantID, period).Scan(
		&item.TenantID, &item.Period, &item.Status, &item.RequestedBy, &requestedAt, &item.RequestReason, &decidedBy, &decidedAt, &decisionReason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get billing settlement request: %w", err)
	}
	item.RequestedAt = requestedAt.Time
	item.DecidedBy = decidedBy.String
	item.DecisionReason = decisionReason.String
	if decidedAt.Valid {
		value := decidedAt.Time
		item.DecidedAt = &value
	}
	return &item, nil
}

func (p *PricingStore) DecideBillingSettlement(ctx context.Context, scope tenancy.TenantScope, period, actorID, decision, reason string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if decision != "approved" && decision != "rejected" {
		return errors.New("settlement decision must be approved or rejected")
	}
	reason = strings.TrimSpace(reason)
	now := time.Now().UTC()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
UPDATE billing_settlement_requests
SET status=$3, decided_by=$4, decided_at=$5, decision_reason=$6
WHERE tenant_id=$1 AND period=$2 AND status='pending'`,
		scope.TenantID, period, decision, actorID, now, reason)
	if err != nil {
		return fmt.Errorf("decide billing settlement: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return pricing.ErrSettlementRequestNotFound
	}
	if err := appendSettlementEvent(ctx, tx, scope.TenantID, period, decision, actorID, reason, now); err != nil {
		return err
	}
	return tx.Commit()
}

func appendSettlementEvent(ctx context.Context, tx *sql.Tx, tenantID, period, action, actorID, reason string, occurredAt time.Time) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_settlement_events(id, tenant_id, period, action, actor_id, reason, occurred_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`, uuid.NewString(), tenantID, period, action, actorID, reason, occurredAt); err != nil {
		return fmt.Errorf("append billing settlement event: %w", err)
	}
	return nil
}

func (p *PricingStore) ListBillingSettlementRequests(ctx context.Context, scope tenancy.TenantScope) ([]pricing.BillingSettlementRequest, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := p.db.QueryContext(ctx, `
SELECT tenant_id, period, status, requested_by, requested_at, request_reason, decided_by, decided_at, decision_reason
FROM billing_settlement_requests WHERE tenant_id=$1 ORDER BY requested_at DESC`, scope.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list billing settlement requests: %w", err)
	}
	defer rows.Close()
	var result []pricing.BillingSettlementRequest
	for rows.Next() {
		var item pricing.BillingSettlementRequest
		var requestedAt databaseTime
		var decidedAt nullableDatabaseTime
		var decidedBy, decisionReason sql.NullString
		if err := rows.Scan(&item.TenantID, &item.Period, &item.Status, &item.RequestedBy, &requestedAt, &item.RequestReason, &decidedBy, &decidedAt, &decisionReason); err != nil {
			return nil, fmt.Errorf("scan billing settlement request: %w", err)
		}
		item.RequestedAt = requestedAt.Time
		item.DecidedBy = decidedBy.String
		item.DecisionReason = decisionReason.String
		if decidedAt.Valid {
			value := decidedAt.Time
			item.DecidedAt = &value
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *PricingStore) ListBillingSettlementEvents(ctx context.Context, scope tenancy.TenantScope, period string, limit, offset int) ([]pricing.BillingSettlementEvent, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 5000 {
		limit = 5000
	}
	if offset < 0 {
		offset = 0
	}
	query := `SELECT id, tenant_id, period, action, actor_id, reason, occurred_at FROM billing_settlement_events WHERE tenant_id=$1`
	args := []any{scope.TenantID}
	if period != "" {
		query += ` AND period=$2`
		args = append(args, period)
	}
	query += fmt.Sprintf(` ORDER BY occurred_at DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, offset)
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list billing settlement events: %w", err)
	}
	defer rows.Close()
	var result []pricing.BillingSettlementEvent
	for rows.Next() {
		var item pricing.BillingSettlementEvent
		var occurredAt databaseTime
		if err := rows.Scan(&item.ID, &item.TenantID, &item.Period, &item.Action, &item.ActorID, &item.Reason, &occurredAt); err != nil {
			return nil, fmt.Errorf("scan billing settlement event: %w", err)
		}
		item.OccurredAt = occurredAt.Time
		result = append(result, item)
	}
	return result, rows.Err()
}
