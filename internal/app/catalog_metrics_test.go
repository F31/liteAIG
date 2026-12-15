package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWriteCatalogRefreshMetrics(t *testing.T) {
	recordCatalogRefreshFailure()
	recordCatalogRefreshSuccess(true, 25*time.Millisecond)
	var output strings.Builder
	writeCatalogRefreshMetrics(func(format string, args ...any) {
		_, _ = fmt.Fprintf(&output, format, args...)
	})
	text := output.String()
	for _, want := range []string{
		"liteaig_catalog_refresh_total{result=\"success\"}",
		"liteaig_catalog_refresh_total{result=\"failure\"}",
		"liteaig_catalog_version_changes_total",
		"liteaig_catalog_last_success_timestamp_seconds",
		"liteaig_catalog_last_refresh_duration_seconds",
		"liteaig_catalog_last_failure_timestamp_seconds",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, text)
		}
	}
}
