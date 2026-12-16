package sqlrepo

import (
	"context"
	"testing"

	"github.com/F31/liteAIG/internal/platform/storage/sqlite"
	"github.com/F31/liteAIG/migrations"
	"github.com/google/uuid"
)

type uuidIDs struct{}

func (uuidIDs) New() (string, error) { return uuid.NewString(), nil }

func TestAuditRecordWithDetails(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, "file:audit-details?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	tenantID := "00000000-0000-4000-8000-000000000401"
	if _, err := db.ExecContext(ctx, `INSERT INTO tenants(id, public_ref, name, status) VALUES ($1, 'audit-details', 'Audit', 'active')`, tenantID); err != nil {
		t.Fatal(err)
	}
	recorder := NewAuditRecorder(db, uuidIDs{})
	if err := recorder.RecordWithDetails(ctx, tenantID, "admin-1", "billing.period.reopen", "billing_period", "2026-01", map[string]any{"period": "2026-01", "reason": "invoice correction"}); err != nil {
		t.Fatal(err)
	}
	records, err := NewAuditRepository(db).List(ctx, tenantID, 10, 0)
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%+v err=%v", records, err)
	}
	if records[0].Details["reason"] != "invoice correction" || records[0].ResourceID != "2026-01" {
		t.Fatalf("record=%+v", records[0])
	}
}
