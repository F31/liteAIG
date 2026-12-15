package accounting_test

import (
	"context"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/finops/accounting"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/platform/clock"
)

type pressureSpool struct {
	stats accounting.SpoolStats
}

func (s *pressureSpool) Append(context.Context, accounting.SpoolRecord) error { return nil }
func (s *pressureSpool) Pending(context.Context, int) ([]accounting.SpoolRecord, error) {
	return nil, nil
}
func (s *pressureSpool) Commit(context.Context, []string) error { return nil }
func (s *pressureSpool) Stats(context.Context) (accounting.SpoolStats, error) {
	return s.stats, nil
}
func (s *pressureSpool) TenantUsage(context.Context, string) (int64, int64, error) {
	return 0, 0, nil
}

type recordingSpoolMetrics struct {
	events, bytes int64
	ingested      int64
}

func (m *recordingSpoolMetrics) RecordSpoolUsage(events, bytes int64, _ time.Duration) {
	m.events, m.bytes = events, bytes
}
func (m *recordingSpoolMetrics) RecordSpoolIngested(count int64) { m.ingested += count }

type recordingEventSink struct{ events []contracts.DomainEvent }

func (s *recordingEventSink) Emit(_ context.Context, event contracts.DomainEvent) error {
	s.events = append(s.events, event)
	return nil
}

func TestSpoolPressureReporterMetricsAndThresholds(t *testing.T) {
	spool := &pressureSpool{stats: accounting.SpoolStats{Events: 8, Bytes: 80, OldestAge: 2 * time.Second}}
	metrics := &recordingSpoolMetrics{}
	sink := &recordingEventSink{}
	reporter := accounting.NewSpoolPressureReporter(spool, metrics, sink, clock.System{})
	policy := accounting.SpoolPolicy{Mode: "soft", WarnThreshold: 0.7, CriticalThreshold: 0.9, HardThreshold: 1.0, QuotaBytes: 100}
	facts := accounting.Facts{UsageEventID: "usage", RequestID: "request", TenantID: "tenant", ProjectID: "project", CompletedAt: time.Unix(1, 0)}
	reporter.Record(context.Background(), facts, policy)
	if metrics.events != 8 || metrics.bytes != 80 {
		t.Fatalf("metrics = %+v", metrics)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != "accounting.spool.warning" || sink.events[0].Attributes["severity"] != "warning" {
		t.Fatalf("warning events = %+v", sink.events)
	}
	spool.stats.Bytes = 95
	reporter.Record(context.Background(), facts, policy)
	if len(sink.events) != 2 || sink.events[1].Kind != "accounting.spool.critical" || sink.events[1].Attributes["severity"] != "critical" {
		t.Fatalf("critical events = %+v", sink.events)
	}
	reporter.Failure(context.Background(), facts, accounting.ErrSpoolFull)
	if len(sink.events) != 3 || sink.events[2].Kind != "accounting.spool.full" || sink.events[2].Attributes["mode"] != "soft" {
		t.Fatalf("failure events = %+v", sink.events)
	}
}
