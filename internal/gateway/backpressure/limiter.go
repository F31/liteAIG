// Package backpressure bounds gateway concurrency and queues so slow upstreams
// or databases cannot accumulate unbounded goroutines, connections and memory.
package backpressure

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
)

const (
	DefaultMaxConcurrent = 1024
	DefaultMaxQueue      = 256
	DefaultQueueTimeout  = 2 * time.Second
)

var (
	ErrOverloaded   = errors.New("gateway concurrency limit reached and queue is full")
	ErrQueueTimeout = errors.New("gateway queue wait timed out")
)

// Config controls one process-wide gateway admission limiter.
type Config struct {
	MaxConcurrent int
	MaxQueue      int
	QueueTimeout  time.Duration
}

func DefaultConfig() Config {
	return Config{MaxConcurrent: DefaultMaxConcurrent, MaxQueue: DefaultMaxQueue, QueueTimeout: DefaultQueueTimeout}
}

type Limiter struct {
	maxConcurrent int
	maxQueue      int
	queueTimeout  time.Duration

	mu      sync.Mutex
	active  int
	waiters []chan struct{}
}

type Stats struct {
	Active int
	Queued int
}

func New(cfg Config) (*Limiter, error) {
	if cfg.MaxConcurrent <= 0 {
		return nil, errors.New("backpressure: max concurrent must be positive")
	}
	if cfg.MaxQueue < 0 {
		return nil, errors.New("backpressure: max queue must not be negative")
	}
	if cfg.MaxQueue > 0 && cfg.QueueTimeout <= 0 {
		return nil, errors.New("backpressure: queue timeout must be positive when queueing is enabled")
	}
	return &Limiter{maxConcurrent: cfg.MaxConcurrent, maxQueue: cfg.MaxQueue, queueTimeout: cfg.QueueTimeout}, nil
}

// Acquire reserves a request slot. It returns a release function that is safe
// to call more than once. When the active limit is reached, the caller waits
// in a bounded FIFO queue until a slot is released, its wait deadline expires,
// or its context is canceled.
func (l *Limiter) Acquire(ctx context.Context) (func(), error) {
	if l == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	if l.active < l.maxConcurrent {
		l.active++
		l.mu.Unlock()
		return l.releaseHandle(), nil
	}
	if len(l.waiters) >= l.maxQueue {
		l.mu.Unlock()
		return nil, ErrOverloaded
	}
	waiter := make(chan struct{}, 1)
	l.waiters = append(l.waiters, waiter)
	l.mu.Unlock()

	timer := time.NewTimer(l.queueTimeout)
	defer timer.Stop()
	select {
	case <-waiter:
		return l.releaseHandle(), nil
	case <-timer.C:
		return l.cancelWaiter(waiter, ErrQueueTimeout)
	case <-ctx.Done():
		return l.cancelWaiter(waiter, ctx.Err())
	}
}

func (l *Limiter) cancelWaiter(waiter chan struct{}, cause error) (func(), error) {
	l.mu.Lock()
	for i, queued := range l.waiters {
		if queued == waiter {
			l.waiters = append(l.waiters[:i], l.waiters[i+1:]...)
			l.mu.Unlock()
			return nil, cause
		}
	}
	l.mu.Unlock()
	// A slot was handed off concurrently with cancellation; drain the handoff
	// token and return the slot to the pool.
	select {
	case <-waiter:
	default:
	}
	l.releaseSlot()
	return nil, cause
}

func (l *Limiter) releaseHandle() func() {
	var once sync.Once
	return func() { once.Do(l.releaseSlot) }
}

func (l *Limiter) releaseSlot() {
	l.mu.Lock()
	if len(l.waiters) > 0 {
		next := l.waiters[0]
		l.waiters = l.waiters[1:]
		next <- struct{}{} // buffered handoff while holding the lock
		l.mu.Unlock()
		return
	}
	l.active--
	l.mu.Unlock()
}

func (l *Limiter) Stats() Stats {
	if l == nil {
		return Stats{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return Stats{Active: l.active, Queued: len(l.waiters)}
}

// Wrap rejects excess HTTP requests with a retryable 503 JSON response and
// releases the slot only after the handler (including any stream) completes.
func (l *Limiter) Wrap(next http.Handler) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release, err := l.Acquire(r.Context())
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]string{
					"message": "gateway overloaded",
					"type":    "server_error",
					"code":    "GATEWAY_OVERLOADED",
				},
			})
			return
		}
		defer release()
		next.ServeHTTP(w, r)
	})
}
