package accounting

import (
	"context"
	"errors"

	"github.com/F31/liteAIG/internal/kernel/contracts"
)

// SpoolPressureReporter emits low-cardinality spool metrics and pressure
// events. It is shared by the request accounting path and recovery loop so
// warning thresholds do not drift between them.
type SpoolPressureReporter struct {
	spool   Spool
	metrics SpoolMetrics
	sink    contracts.EventSink
	clock   contracts.Clock
}

func NewSpoolPressureReporter(spool Spool, metrics SpoolMetrics, sink contracts.EventSink, clock contracts.Clock) *SpoolPressureReporter {
	return &SpoolPressureReporter{spool: spool, metrics: metrics, sink: sink, clock: clock}
}

// Record samples spool usage and emits warning/critical pressure events.
func (r *SpoolPressureReporter) Record(ctx context.Context, facts Facts, policy SpoolPolicy) {
	if r == nil || r.spool == nil {
		return
	}
	stats, err := r.spool.Stats(ctx)
	if err != nil {
		return
	}
	if r.metrics != nil {
		r.metrics.RecordSpoolUsage(stats.Events, stats.Bytes, stats.OldestAge)
	}
	pressure := ClassifySpoolPressure(ratioFor(policy, stats.Events, stats.Bytes), policy)
	if pressure != SpoolWarn && pressure != SpoolCritical {
		return
	}
	kind, severity := "accounting.spool.warning", "warning"
	if pressure == SpoolCritical {
		kind, severity = "accounting.spool.critical", "critical"
	}
	r.emit(ctx, facts, facts.UsageEventID+".pressure", kind, map[string]string{"severity": severity, "mode": policy.Mode})
}

// Failure records a soft-mode spool outage/drop as a critical event. The raw
// internal error is intentionally not exposed in event attributes.
func (r *SpoolPressureReporter) Failure(ctx context.Context, facts Facts, cause error) {
	if r == nil {
		return
	}
	kind := "accounting.spool.unavailable"
	if errors.Is(cause, ErrSpoolFull) {
		kind = "accounting.spool.full"
	}
	r.emit(ctx, facts, facts.UsageEventID+".spool", kind, map[string]string{"mode": "soft", "severity": "critical"})
}

func (r *SpoolPressureReporter) emit(ctx context.Context, facts Facts, id, kind string, attributes map[string]string) {
	if r.sink == nil {
		return
	}
	occurredAt := facts.CompletedAt
	if r.clock != nil {
		occurredAt = r.clock.Now()
	}
	_ = r.sink.Emit(context.WithoutCancel(ctx), contracts.DomainEvent{
		ID: id, Kind: kind, OccurredAt: occurredAt,
		TenantID: facts.TenantID, ProjectID: facts.ProjectID, RequestID: facts.RequestID, Attributes: attributes,
	})
}
