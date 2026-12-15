package app

import (
	"sync/atomic"

	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
)

const (
	defaultMaxStreamBytes       = 16 << 20
	defaultMaxActiveStreamBytes = 256 << 20
)

// streamBudget enforces both a per-stream response byte limit and a shared
// in-flight byte budget across all active streams. Bytes are reserved before a
// chunk is processed and released only when the request completes, so slow or
// huge streams cannot exhaust memory unnoticed.
type streamBudget struct {
	maxPerStream int64
	maxTotal     int64
	total        atomic.Int64
}

func newStreamBudget(maxPerStream, maxTotal int64) *streamBudget {
	return &streamBudget{maxPerStream: maxPerStream, maxTotal: maxTotal}
}

func (b *streamBudget) acquire(used *int64, n int64) error {
	if b == nil || n <= 0 {
		return nil
	}
	if b.maxPerStream > 0 && (*used > b.maxPerStream-n) {
		return &kernelerrors.Error{Code: "STREAM_TOO_LARGE", Message: "stream exceeds configured response byte limit"}
	}
	if b.maxTotal <= 0 {
		*used += n
		return nil
	}
	for {
		current := b.total.Load()
		if current > b.maxTotal-n {
			return &kernelerrors.Error{Code: "STREAM_TOO_LARGE", Message: "active stream memory budget exceeded", Retryable: true}
		}
		if b.total.CompareAndSwap(current, current+n) {
			*used += n
			return nil
		}
	}
}

func (b *streamBudget) release(n int64) {
	if b == nil || n <= 0 {
		return
	}
	b.total.Add(-n)
}
