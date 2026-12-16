package sqlrepo

import (
	"context"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/finops/pricing"
	"github.com/F31/liteAIG/internal/platform/storage/sqlite"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/F31/liteAIG/migrations"
	"github.com/google/uuid"
)

func TestPricingVersionStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, "file:pricing-versions?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	tenantID := "00000000-0000-4000-8000-000000000201"
	if _, err := db.ExecContext(ctx, `INSERT INTO tenants(id, public_ref, name, status) VALUES ('`+tenantID+`', 'ref-pricing', 'Pricing', 'active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO projects(id, tenant_id, name, status) VALUES ('00000000-0000-4000-8000-000000000202', '`+tenantID+`', 'Pricing Project', 'active')`); err != nil {
		t.Fatal(err)
	}
	store := NewPricingStore(db)
	scope := tenancy.TenantScope{TenantID: tenantID}
	first, err := store.CreateVersion(ctx, scope, pricing.VersionRecord{
		ID: uuid.NewString(), Kind: "reference", Currency: "USD",
		Rates:     []pricing.Rate{{Model: "m", Currency: "USD", InputPerMillion: 1, OutputPerMillion: 2}},
		CreatedBy: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || first.Status != "active" || first.EffectiveFrom.IsZero() || first.EffectiveTo != nil {
		t.Fatalf("first version = %+v", first)
	}
	if active, err := store.ActiveVersion(ctx, scope, "reference"); err != nil || active == nil || active.Version != 1 {
		t.Fatalf("active = %+v err=%v", active, err)
	}
	second, err := store.CreateVersion(ctx, scope, pricing.VersionRecord{
		ID: uuid.NewString(), Kind: "reference", Currency: "USD",
		Rates:     []pricing.Rate{{Model: "m", Currency: "USD", InputPerMillion: 3, OutputPerMillion: 4}},
		CreatedBy: "admin", CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 || second.EffectiveFrom.IsZero() {
		t.Fatalf("second version = %+v", second)
	}
	versions, err := store.ListVersions(ctx, scope, "reference")
	if err != nil || len(versions) != 2 || versions[0].Status != "active" || versions[1].Status != "archived" {
		t.Fatalf("versions=%+v err=%v", versions, err)
	}
	if versions[0].EffectiveTo != nil || versions[1].EffectiveTo == nil {
		t.Fatalf("effective windows=%+v", versions)
	}
	override := pricing.ProjectPriceOverride{TenantID: tenantID, ProjectID: "00000000-0000-4000-8000-000000000202", LogicalModel: "chat", Currency: "USD", InputPerMillion: 1, OutputPerMillion: 2, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := store.UpsertProjectPriceOverride(ctx, scope, override); err != nil {
		t.Fatal(err)
	}
	if err := store.ActivateVersion(ctx, scope, "reference", first.ID); err != nil {
		t.Fatal(err)
	}
	versions, err = store.ListVersions(ctx, scope, "reference")
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, item := range versions {
		status[item.ID] = item.Status
	}
	if status[first.ID] != "active" || status[second.ID] != "archived" {
		t.Fatalf("activated statuses=%+v", status)
	}
	reactivated, err := store.ActiveVersion(ctx, scope, "reference")
	if err != nil || reactivated == nil || reactivated.ID != first.ID || reactivated.EffectiveTo != nil {
		t.Fatalf("reactivated=%+v err=%v", reactivated, err)
	}
	overrides, err := store.ListProjectPriceOverrides(ctx, scope, override.ProjectID)
	if err != nil || len(overrides) != 1 || overrides[0].LogicalModel != "chat" {
		t.Fatalf("overrides=%+v err=%v", overrides, err)
	}
	if err := store.RemoveProjectPriceOverride(ctx, scope, override.ProjectID, "chat"); err != nil {
		t.Fatal(err)
	}
	cost := 0.5
	margin := 0.25
	if _, err := store.CreateBillingSnapshot(ctx, scope, "2026-12", "admin", []pricing.LedgerEntry{{RequestID: "req-1", TenantID: tenantID, ProjectID: override.ProjectID, LogicalModel: "chat", BilledAmount: 0.75, Currency: "USD", ProviderCost: &cost, GrossMargin: &margin, PricingVersion: "v1", PricingSource: "selling", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateBillingSnapshot(ctx, scope, "2026-12", "admin", []pricing.LedgerEntry{{RequestID: "req-2", TenantID: tenantID, LogicalModel: "chat", BilledAmount: 1, Currency: "USD", PricingVersion: "v1", PricingSource: "selling"}}); err != nil {
		t.Fatal(err)
	}
	snapshots, err := store.ListBillingSnapshots(ctx, scope, "2026-12")
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("snapshots=%+v err=%v", snapshots, err)
	}
	got, err := store.GetBillingSnapshot(ctx, scope, snapshots[0].ID)
	if err != nil || got == nil || got.EntryCount != 1 {
		t.Fatalf("snapshot=%+v err=%v", got, err)
	}
	billingPeriods, err := store.ListBillingPeriods(ctx, scope)
	if err != nil || len(billingPeriods) != 1 || billingPeriods[0].Status != "open" || billingPeriods[0].SnapshotCount != 2 {
		t.Fatalf("periods=%+v err=%v", billingPeriods, err)
	}
	settleEntry := []pricing.LedgerEntry{{RequestID: "req-3", TenantID: tenantID, LogicalModel: "chat", BilledAmount: 2, Currency: "USD", PricingVersion: "v1", PricingSource: "selling"}}
	if count, err := store.SettleBillingPeriod(ctx, scope, "2026-12", "admin", settleEntry); err != nil || count != 1 {
		t.Fatalf("settle december count=%d err=%v", count, err)
	}
	billingPeriods, err = store.ListBillingPeriods(ctx, scope)
	if err != nil || len(billingPeriods) != 1 || billingPeriods[0].Status != "locked" || billingPeriods[0].LockedBy != "admin" {
		t.Fatalf("locked periods=%+v err=%v", billingPeriods, err)
	}
	if _, err := store.CreateBillingSnapshot(ctx, scope, "2026-12", "admin", []pricing.LedgerEntry{{RequestID: "req-4", TenantID: tenantID, LogicalModel: "chat", BilledAmount: 3, Currency: "USD", PricingVersion: "v1", PricingSource: "selling"}}); err != pricing.ErrBillingPeriodLocked {
		t.Fatalf("locked snapshot err = %v", err)
	}
	if count, err := store.SettleBillingPeriod(ctx, scope, "2026-11", "system", settleEntry); err != nil || count != 1 {
		t.Fatalf("settle count=%d err=%v", count, err)
	}
	if count, err := store.SettleBillingPeriod(ctx, scope, "2026-11", "system", settleEntry); err != nil || count != 0 {
		t.Fatalf("second settle count=%d err=%v", count, err)
	}
	settled, err := store.ListBillingSnapshots(ctx, scope, "2026-11")
	if err != nil || len(settled) != 1 {
		t.Fatalf("settled snapshots=%+v err=%v", settled, err)
	}
	settledPeriods, err := store.ListBillingPeriods(ctx, scope)
	if err != nil || len(settledPeriods) != 2 || settledPeriods[0].Status != "locked" {
		t.Fatalf("settled periods=%+v err=%v", settledPeriods, err)
	}
	if err := store.ReopenBillingPeriod(ctx, scope, "2026-11", "admin"); err != nil {
		t.Fatal(err)
	}
	settledPeriods, err = store.ListBillingPeriods(ctx, scope)
	if err != nil || len(settledPeriods) != 2 || settledPeriods[1].Status != "open" || settledPeriods[1].AutoClose {
		t.Fatalf("reopened periods=%+v err=%v", settledPeriods, err)
	}
	if count, err := store.SettleBillingPeriod(ctx, scope, "2026-11", "admin", settleEntry); err != nil || count != 1 {
		t.Fatalf("manual settle reopened count=%d err=%v", count, err)
	}
	if err := store.ReopenBillingPeriod(ctx, scope, "2026-11", "admin"); err != nil {
		t.Fatal(err)
	}
	if err := store.ReopenBillingPeriod(ctx, scope, "2026-10", "admin"); err != pricing.ErrBillingPeriodNotLocked {
		t.Fatalf("reopen unlocked err=%v", err)
	}
	request, err := store.RequestBillingSettlement(ctx, scope, "2026-11", "admin", "close month")
	if err != nil || request.Status != "pending" {
		t.Fatalf("request=%+v err=%v", request, err)
	}
	gotRequest, err := store.GetBillingSettlementRequest(ctx, scope, "2026-11")
	if err != nil || gotRequest == nil || gotRequest.RequestReason != "close month" {
		t.Fatalf("got request=%+v err=%v", gotRequest, err)
	}
	requests, err := store.ListBillingSettlementRequests(ctx, scope)
	if err != nil || len(requests) != 1 || requests[0].Status != "pending" {
		t.Fatalf("requests=%+v err=%v", requests, err)
	}
	if err := store.DecideBillingSettlement(ctx, scope, "2026-11", "approver", "approved", "ok"); err != nil {
		t.Fatal(err)
	}
	decided, err := store.GetBillingSettlementRequest(ctx, scope, "2026-11")
	if err != nil || decided.Status != "approved" || decided.DecidedBy != "approver" {
		t.Fatalf("decided=%+v err=%v", decided, err)
	}
	if err := store.DecideBillingSettlement(ctx, scope, "2026-11", "approver", "rejected", "too late"); err != pricing.ErrSettlementRequestNotFound {
		t.Fatalf("second decision err=%v", err)
	}
	events, err := store.ListBillingSettlementEvents(ctx, scope, "2026-11", 10, 0)
	if err != nil || len(events) != 2 || events[0].Action != "approved" || events[1].Action != "requested" {
		t.Fatalf("events=%+v err=%v", events, err)
	}
	page, err := store.ListBillingSettlementEvents(ctx, scope, "2026-11", 1, 1)
	if err != nil || len(page) != 1 || page[0].Action != "requested" {
		t.Fatalf("event page=%+v err=%v", page, err)
	}
	job, err := store.CreateBillingExportJob(ctx, scope, "settlement_events", "2026-11", "", "", "admin")
	if err != nil || job.Status != "queued" {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	claimed, err := store.ClaimBillingExportJob(ctx, scope, job.ID)
	if err != nil || !claimed {
		t.Fatalf("claim=%v err=%v", claimed, err)
	}
	if err := store.CompleteBillingExportJob(ctx, scope, job.ID, "completed", "events.csv", "a,b", ""); err != nil {
		t.Fatal(err)
	}
	done, err := store.GetBillingExportJob(ctx, scope, job.ID)
	if err != nil || done.Status != "completed" || done.Content != "a,b" {
		t.Fatalf("done=%+v err=%v", done, err)
	}
	jobs, err := store.ListBillingExportJobs(ctx, scope, 10)
	if err != nil || len(jobs) != 1 || jobs[0].FileName != "events.csv" || jobs[0].Attempts != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	if err := store.RevokeBillingExportJob(ctx, scope, job.ID); err != nil {
		t.Fatal(err)
	}
	if revoked, err := store.GetBillingExportJob(ctx, scope, job.ID); err != nil || !revoked.Revoked {
		t.Fatalf("revoked=%+v err=%v", revoked, err)
	}
	retryJob, err := store.CreateBillingExportJob(ctx, scope, "settlement_events", "2026-11", "", "", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := store.ClaimBillingExportJob(ctx, scope, retryJob.ID); err != nil || !claimed {
		t.Fatalf("retry claim=%v err=%v", claimed, err)
	}
	if err := store.CompleteBillingExportJob(ctx, scope, retryJob.ID, "failed", "", "", "boom"); err != nil {
		t.Fatal(err)
	}
	if count, err := store.RequeueBillingExportJobs(ctx, scope, 3); err != nil || count != 1 {
		t.Fatalf("requeue count=%d err=%v", count, err)
	}
	retried, err := store.GetBillingExportJob(ctx, scope, retryJob.ID)
	if err != nil || retried.Status != "queued" || retried.Attempts != 1 {
		t.Fatalf("retried=%+v err=%v", retried, err)
	}
}
