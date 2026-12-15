package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/platform/clock"
	"github.com/F31/liteAIG/internal/platform/storage/spool"
	"github.com/F31/liteAIG/internal/tenancy"
)

type collectingSink struct{ events []contracts.DomainEvent }

func (s *collectingSink) Emit(_ context.Context, event contracts.DomainEvent) error {
	s.events = append(s.events, event)
	return nil
}

type recordingAccountingRepo struct {
	calls int
}

func (r *recordingAccountingRepo) Finalize(context.Context, accounting.Facts) (bool, error) {
	r.calls++
	return true, nil
}
func (r *recordingAccountingRepo) GetRequest(context.Context, tenancy.TenantScope, string) (*accounting.RequestRecord, error) {
	return nil, nil
}
func (r *recordingAccountingRepo) ListRequests(context.Context, tenancy.TenantScope, int) ([]accounting.RequestRecord, error) {
	return nil, nil
}
func (r *recordingAccountingRepo) GetUsage(context.Context, tenancy.TenantScope, string) (*accounting.UsageRecord, error) {
	return nil, nil
}

func TestSpoolAccountingRoutingAndSoftDegradation(t *testing.T) {
	registry := &runtime.ActiveRegistry{}
	registry.ActivateTenant("ref-a", runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant-a", TenantRef: "ref-a", Status: "active", Version: 1,
		Spool: runtime.SpoolPolicy{Mode: "soft", WarnThreshold: 0.7, CriticalThreshold: 0.9, HardThreshold: 1.0},
	}))

	direct := &recordingAccountingRepo{}
	spoolHandle, err := spool.New(spool.Config{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	sink := &collectingSink{}
	repo := newSpoolAccounting(direct, spoolHandle, registry, accounting.NewSpoolPressureReporter(spoolHandle, nil, sink, clock.System{}), "direct")

	// A tenant with a spool policy appends to the spool, not the database.
	created, err := repo.Finalize(context.Background(), accounting.Facts{UsageEventID: "u1", RequestID: "r1", TenantID: "tenant-a", ProjectID: "p", CompletedAt: time.Now()})
	if err != nil || !created {
		t.Fatalf("Finalize() = %v, %v, want created", created, err)
	}
	if direct.calls != 0 {
		t.Fatalf("direct calls = %d, want 0 (spool-policy tenant)", direct.calls)
	}
	events, _, err := spoolHandle.TenantUsage(context.Background(), "tenant-a")
	if err != nil || events != 1 {
		t.Fatalf("tenant usage = %d, %v, want 1 pending event", events, err)
	}

	// A tenant without a snapshot writes straight through.
	if _, err := repo.Finalize(context.Background(), accounting.Facts{UsageEventID: "u2", RequestID: "r2", TenantID: "tenant-x"}); err != nil {
		t.Fatal(err)
	}
	if direct.calls != 1 {
		t.Fatalf("direct calls = %d, want 1 (unknown tenant)", direct.calls)
	}

	// Soft mode degrades on spool failure: the request still succeeds.
	if err := spoolHandle.Close(); err != nil {
		t.Fatal(err)
	}
	created, err = repo.Finalize(context.Background(), accounting.Facts{UsageEventID: "u3", RequestID: "r3", TenantID: "tenant-a"})
	if err != nil || created {
		t.Fatalf("soft degradation = %v, %v, want success without error", created, err)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != "accounting.spool.unavailable" || sink.events[0].Attributes["mode"] != "soft" {
		t.Fatalf("spool degradation events = %+v", sink.events)
	}

	// Hard mode surfaces spool failure to the request.
	hardRegistry := &runtime.ActiveRegistry{}
	hardRegistry.ActivateTenant("ref-h", runtime.NewTenantSnapshot(runtime.TenantSnapshotData{
		TenantID: "tenant-h", TenantRef: "ref-h", Status: "active", Version: 1,
		Spool: runtime.SpoolPolicy{Mode: "hard", WarnThreshold: 0.7, CriticalThreshold: 0.9, HardThreshold: 1.0},
	}))
	hardRepo := newSpoolAccounting(direct, spoolHandle, hardRegistry, accounting.NewSpoolPressureReporter(spoolHandle, nil, &collectingSink{}, clock.System{}), "direct")
	if _, err := hardRepo.Finalize(context.Background(), accounting.Facts{UsageEventID: "u4", RequestID: "r4", TenantID: "tenant-h"}); !errors.Is(err, accounting.ErrSpoolUnavailable) {
		t.Fatalf("hard mode error = %v, want ErrSpoolUnavailable", err)
	}
}

func TestAccountingSpoolLocation(t *testing.T) {
	if got, ok := accountingSpoolLocation("file:/tmp/data/lite.db?mode=rwc", ""); !ok || got != "/tmp/data/liteaig-spool/accounting" {
		t.Fatalf("sqlite location = %q, %v", got, ok)
	}
	if got, ok := accountingSpoolLocation("postgres://example/db", " /var/lib/liteaig/spool "); !ok || got != "/var/lib/liteaig/spool" {
		t.Fatalf("override location = %q, %v", got, ok)
	}
	if _, ok := accountingSpoolLocation("postgres://example/db", ""); ok {
		t.Fatal("postgres without override must not derive a spool directory")
	}
}

func TestSpoolAccountingDefaultModeForUnconfiguredTenants(t *testing.T) {
	ctx := context.Background()
	direct := &recordingAccountingRepo{}
	spoolHandle, err := spool.New(spool.Config{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer spoolHandle.Close()
	registry := &runtime.ActiveRegistry{}
	repo := newSpoolAccounting(direct, spoolHandle, registry, accounting.NewSpoolPressureReporter(spoolHandle, nil, &collectingSink{}, clock.System{}), "soft")
	created, err := repo.Finalize(ctx, accounting.Facts{UsageEventID: "u-default", RequestID: "r-default", TenantID: "tenant-without-policy", CompletedAt: time.Now()})
	if err != nil || !created {
		t.Fatalf("default soft spool = %v, %v", created, err)
	}
	if direct.calls != 0 {
		t.Fatalf("direct calls = %d, want 0", direct.calls)
	}
	if events, _, err := spoolHandle.TenantUsage(ctx, "tenant-without-policy"); err != nil || events != 1 {
		t.Fatalf("spool usage = %d, %v", events, err)
	}
}

func TestNormalizeAccountingSpoolDefaultMode(t *testing.T) {
	for input, want := range map[string]string{"": "direct", "direct": "direct", "SOFT": "soft", " hard ": "hard"} {
		got, err := normalizeAccountingSpoolDefaultMode(input)
		if err != nil || got != want {
			t.Fatalf("normalize(%q) = %q, %v", input, got, err)
		}
	}
	if _, err := normalizeAccountingSpoolDefaultMode("all"); err == nil {
		t.Fatal("invalid default mode accepted")
	}
}
