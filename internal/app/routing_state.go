package app

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/F31/liteAIG/internal/kernel/contracts"
)

const (
	routingStateLogInterval  = time.Minute
	routingStateEventKind    = "platform.routing_state_degraded"
	routingStateEventTimeout = 2 * time.Second
)

var routingStateLog struct {
	mu   sync.Mutex
	last time.Time
}

// logRoutingStateError records a metrics counter and emits at most one log per
// minute (returns true when the throttle allowed this emission).
func logRoutingStateError(op string, err error) bool {
	recordRoutingStateFailure(op, err)
	routingStateLog.mu.Lock()
	if time.Since(routingStateLog.last) < routingStateLogInterval {
		routingStateLog.mu.Unlock()
		return false
	}
	routingStateLog.last = time.Now()
	routingStateLog.mu.Unlock()
	log.Printf("lite: routing state redis %s failed (fail-open): %v", op, err)
	return true
}

// routingStateErrorObserver builds the Redis routing-state failure reporter:
// metrics/log on every failure (log throttled) plus a throttled platform event
// so operators can alert and audit degraded fail-open routing.
func routingStateErrorObserver(events contracts.EventSink, ids contracts.IDGenerator, clock contracts.Clock) func(op string, err error) {
	return func(op string, err error) {
		if !logRoutingStateError(op, err) || events == nil || ids == nil || clock == nil {
			return
		}
		id, idErr := ids.New()
		if idErr != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), routingStateEventTimeout)
		defer cancel()
		_ = events.Emit(ctx, contracts.DomainEvent{
			ID: id, Kind: routingStateEventKind, OccurredAt: clock.Now(),
			Attributes: map[string]string{"op": op},
		})
	}
}
