package sqlrepo

import (
	"context"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/platform/storage/sqlite"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/F31/liteAIG/migrations"
	"github.com/google/uuid"
)

func TestAccountingListRequestsForPeriod(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, "file:accounting-period?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	tenantID := "00000000-0000-4000-8000-000000000301"
	projectID := "00000000-0000-4000-8000-000000000302"
	if _, err := db.ExecContext(ctx, `INSERT INTO tenants(id, public_ref, name, status) VALUES ($1, 'accounting-period', 'Accounting', 'active')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO projects(id, tenant_id, name, status) VALUES ($1, $2, 'Accounting Project', 'active')`, projectID, tenantID); err != nil {
		t.Fatal(err)
	}
	store := NewAccountingRepository(db)
	for i, received := range []time.Time{time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)} {
		facts := accounting.Facts{UsageEventID: uuid.NewString(), RequestID: uuid.NewString(), TenantID: tenantID, ProjectID: projectID, LogicalModel: "chat", Outcome: "success", UsageSource: "api", SnapshotVersion: 1, SecurityEpoch: 1, ReceivedAt: received, CompletedAt: received}
		if ok, err := store.Finalize(ctx, facts); err != nil || !ok {
			t.Fatalf("finalize %d ok=%v err=%v", i, ok, err)
		}
	}
	items, err := store.ListRequestsForPeriod(ctx, tenancy.TenantScope{TenantID: tenantID}, "2026-01", 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("january items=%+v err=%v", items, err)
	}
	if _, err := store.ListRequestsForPeriod(ctx, tenancy.TenantScope{TenantID: tenantID}, "bad", 10); err == nil {
		t.Fatal("expected invalid period error")
	}
}
