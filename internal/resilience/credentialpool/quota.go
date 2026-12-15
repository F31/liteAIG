package credentialpool

import (
	"strconv"
	"sync"
	"time"
)

const maxQuotaEntries = 4096

// QuotaStore is the pool-facing per-credential quota window counter. Standard
// tier backs it with Redis so quota-aware selection is shared across replicas.
type QuotaStore interface {
	Used(tenantID, credentialID string, window time.Duration) float64
	Add(tenantID, credentialID string, window time.Duration, tokens int64)
}

// QuotaKey identifies one credential quota window in a batch read.
type QuotaKey struct {
	CredentialID string
	Window       time.Duration
}

// QuotaBatchStore is an optional capability for coordinator-backed quota
// stores. One batched read avoids per-credential network round trips during
// quota-aware credential selection; missing entries must map to zero.
type QuotaBatchStore interface {
	UsedMany(tenantID string, keys []QuotaKey) map[QuotaKey]float64
}

type quotaEntry struct {
	windowStart time.Time
	window      time.Duration
	used        float64
}

// QuotaTracker counts credential tokens in fixed, epoch-aligned windows so
// quota_aware pool selection can avoid exhausting a credential early. It is
// best-effort and process-local: misses restart from zero.
// shortcut: epoch-aligned fixed windows; support provider-specific reset times
// if needed. Lite uses this in-memory store; Standard uses the Redis QuotaStore.
type QuotaTracker struct {
	mu      sync.Mutex
	entries map[string]quotaEntry
	clock   func() time.Time
}

// NewQuotaTracker builds a tracker using clock; a nil clock uses time.Now.
func NewQuotaTracker(clock func() time.Time) *QuotaTracker {
	if clock == nil {
		clock = time.Now
	}
	return &QuotaTracker{entries: map[string]quotaEntry{}, clock: clock}
}

func quotaKey(tenantID, credentialID string, window time.Duration) string {
	return tenantID + "\x00" + credentialID + "\x00" + strconv.FormatInt(int64(window/time.Second), 10)
}

func (t *QuotaTracker) currentWindow(window time.Duration, now time.Time) time.Time {
	return now.Truncate(window)
}

// Used returns tokens consumed by the credential in the current window.
func (t *QuotaTracker) Used(tenantID, credentialID string, window time.Duration) float64 {
	if t == nil || credentialID == "" || window <= 0 {
		return 0
	}
	now := t.clock()
	start := t.currentWindow(window, now)
	key := quotaKey(tenantID, credentialID, window)
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.entries[key]
	if !ok || !entry.windowStart.Equal(start) {
		return 0
	}
	return entry.used
}

// Add records tokens consumed by the credential in the current window.
func (t *QuotaTracker) Add(tenantID, credentialID string, window time.Duration, tokens int64) {
	if t == nil || credentialID == "" || window <= 0 || tokens <= 0 {
		return
	}
	now := t.clock()
	start := t.currentWindow(window, now)
	key := quotaKey(tenantID, credentialID, window)
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.entries[key]
	if !ok || !entry.windowStart.Equal(start) {
		if !ok && len(t.entries) >= maxQuotaEntries {
			for existing, item := range t.entries {
				if !item.windowStart.Add(item.window).After(now) {
					delete(t.entries, existing)
				}
			}
			if len(t.entries) >= maxQuotaEntries {
				for existing := range t.entries {
					delete(t.entries, existing)
					break
				}
			}
		}
		entry = quotaEntry{windowStart: start, window: window}
	}
	entry.used += float64(tokens)
	entry.window = window
	t.entries[key] = entry
}
