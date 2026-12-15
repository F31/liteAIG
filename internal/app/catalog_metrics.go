package app

import (
	"sync"
	"time"
)

var catalogRefreshMetrics = struct {
	sync.Mutex
	success      uint64
	failure      uint64
	versionMoves uint64
	lastSuccess  int64
	lastFailure  int64
	lastDuration time.Duration
}{}

func recordCatalogRefreshSuccess(changed bool, duration time.Duration) {
	catalogRefreshMetrics.Lock()
	catalogRefreshMetrics.success++
	if changed {
		catalogRefreshMetrics.versionMoves++
	}
	catalogRefreshMetrics.lastSuccess = time.Now().Unix()
	catalogRefreshMetrics.lastDuration = duration
	catalogRefreshMetrics.Unlock()
}

func recordCatalogRefreshFailure() {
	catalogRefreshMetrics.Lock()
	catalogRefreshMetrics.failure++
	catalogRefreshMetrics.lastFailure = time.Now().Unix()
	catalogRefreshMetrics.Unlock()
}

func writeCatalogRefreshMetrics(write func(string, ...any)) {
	catalogRefreshMetrics.Lock()
	success := catalogRefreshMetrics.success
	failure := catalogRefreshMetrics.failure
	versionMoves := catalogRefreshMetrics.versionMoves
	lastSuccess := catalogRefreshMetrics.lastSuccess
	lastFailure := catalogRefreshMetrics.lastFailure
	lastDuration := catalogRefreshMetrics.lastDuration
	catalogRefreshMetrics.Unlock()
	if success == 0 && failure == 0 {
		return
	}
	write("# HELP liteaig_catalog_refresh_total Dynamic catalog refresh attempts by result.\n")
	write("# TYPE liteaig_catalog_refresh_total counter\n")
	write("liteaig_catalog_refresh_total{result=\"success\"} %d\n", success)
	write("liteaig_catalog_refresh_total{result=\"failure\"} %d\n", failure)
	write("# HELP liteaig_catalog_version_changes_total Successful refreshes whose version or digest changed.\n")
	write("# TYPE liteaig_catalog_version_changes_total counter\n")
	write("liteaig_catalog_version_changes_total %d\n", versionMoves)
	if lastSuccess > 0 {
		write("# HELP liteaig_catalog_last_success_timestamp_seconds Last successful dynamic catalog refresh (unix seconds).\n")
		write("# TYPE liteaig_catalog_last_success_timestamp_seconds gauge\n")
		write("liteaig_catalog_last_success_timestamp_seconds %d\n", lastSuccess)
		write("# HELP liteaig_catalog_last_refresh_duration_seconds Duration of the last successful dynamic catalog refresh.\n")
		write("# TYPE liteaig_catalog_last_refresh_duration_seconds gauge\n")
		write("liteaig_catalog_last_refresh_duration_seconds %f\n", lastDuration.Seconds())
	}
	if lastFailure > 0 {
		write("# HELP liteaig_catalog_last_failure_timestamp_seconds Last failed dynamic catalog refresh (unix seconds).\n")
		write("# TYPE liteaig_catalog_last_failure_timestamp_seconds gauge\n")
		write("liteaig_catalog_last_failure_timestamp_seconds %d\n", lastFailure)
	}
}
