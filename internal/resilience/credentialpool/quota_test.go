package credentialpool

import (
	"testing"
	"time"
)

func TestQuotaTrackerCountsAndRollsWindows(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tracker := NewQuotaTracker(func() time.Time { return now })
	window := time.Hour
	if got := tracker.Used("tenant", "cred-a", window); got != 0 {
		t.Fatalf("initial used = %v", got)
	}
	tracker.Add("tenant", "cred-a", window, 40)
	tracker.Add("tenant", "cred-a", window, 60)
	tracker.Add("tenant", "cred-b", window, 5)
	tracker.Add("other", "cred-a", window, 7)
	if got := tracker.Used("tenant", "cred-a", window); got != 100 {
		t.Fatalf("used = %v, want 100", got)
	}
	if got := tracker.Used("tenant", "cred-b", window); got != 5 {
		t.Fatalf("other credential used = %v, want 5", got)
	}
	if got := tracker.Used("other", "cred-a", window); got != 7 {
		t.Fatalf("other tenant used = %v, want 7", got)
	}
	now = now.Add(time.Hour)
	if got := tracker.Used("tenant", "cred-a", window); got != 0 {
		t.Fatalf("rolled window used = %v, want 0", got)
	}
	tracker.Add("tenant", "cred-a", window, 15)
	if got := tracker.Used("tenant", "cred-a", window); got != 15 {
		t.Fatalf("new window used = %v, want 15", got)
	}
}

func TestQuotaTrackerBoundsEntries(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tracker := NewQuotaTracker(func() time.Time { return now })
	for i := 0; i < maxQuotaEntries+20; i++ {
		tracker.Add("tenant", "cred-"+time.Duration(i).String(), time.Hour, 1)
	}
	tracker.mu.Lock()
	length := len(tracker.entries)
	tracker.mu.Unlock()
	if length > maxQuotaEntries {
		t.Fatalf("entries = %d, want <= %d", length, maxQuotaEntries)
	}
}
