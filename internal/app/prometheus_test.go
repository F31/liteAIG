package app

import (
	"strconv"
	"strings"
	"testing"
)

func validatePrometheusExposition(t *testing.T, body string) {
	t.Helper()
	metricName := func(value string) bool {
		if value == "" {
			return false
		}
		for i, r := range value {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r == ':' || (i > 0 && r >= '0' && r <= '9') {
				continue
			}
			return false
		}
		return true
	}
	histogramBase := func(name string) string {
		for _, suffix := range []string{"_bucket", "_sum", "_count"} {
			if strings.HasSuffix(name, suffix) {
				return strings.TrimSuffix(name, suffix)
			}
		}
		return name
	}
	seenHelp := map[string]bool{}
	seenType := map[string]bool{}
	samples := map[string]bool{}
	lastFamily := ""
	finished := map[string]bool{}
	for lineNo, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			fields := strings.SplitN(line, " ", 4)
			if len(fields) < 4 || (fields[1] != "HELP" && fields[1] != "TYPE") {
				t.Fatalf("line %d: invalid comment %q", lineNo+1, line)
			}
			family := fields[2]
			if !metricName(family) {
				t.Fatalf("line %d: invalid metric name %q", lineNo+1, family)
			}
			if fields[1] == "HELP" {
				if seenHelp[family] || samples[family] {
					t.Fatalf("line %d: HELP for %q appears after data or duplicate", lineNo+1, family)
				}
				seenHelp[family] = true
			} else {
				if seenType[family] || samples[family] {
					t.Fatalf("line %d: TYPE for %q appears after data or duplicate", lineNo+1, family)
				}
				switch fields[3] {
				case "counter", "gauge", "histogram", "summary", "untyped":
				default:
					t.Fatalf("line %d: invalid metric type %q", lineNo+1, fields[3])
				}
				seenType[family] = true
			}
			if family != lastFamily && lastFamily != "" {
				finished[lastFamily] = true
			}
			lastFamily = family
			continue
		}
		family := line
		if brace := strings.IndexByte(family, '{'); brace >= 0 {
			family = family[:brace]
		} else if space := strings.IndexByte(family, ' '); space >= 0 {
			family = family[:space]
		}
		if !metricName(family) {
			t.Fatalf("line %d: invalid sample metric %q", lineNo+1, family)
		}
		base := histogramBase(family)
		if finished[base] {
			t.Fatalf("line %d: samples for %q are not grouped together", lineNo+1, base)
		}
		if !seenHelp[base] || !seenType[base] {
			t.Fatalf("line %d: sample for %q appears before HELP/TYPE", lineNo+1, base)
		}
		if !samples[base] {
			samples[base] = true
		}
		rest := line
		if brace := strings.IndexByte(rest, '}'); brace >= 0 && strings.Contains(rest[:brace], "{") {
			rest = rest[brace+1:]
		} else if space := strings.IndexByte(rest, ' '); space >= 0 {
			rest = rest[space:]
		} else {
			t.Fatalf("line %d: missing sample value", lineNo+1)
		}
		fields := strings.Fields(strings.TrimSpace(rest))
		if len(fields) == 0 || len(fields) > 2 {
			t.Fatalf("line %d: invalid sample tail %q", lineNo+1, line)
		}
		if _, err := strconv.ParseFloat(fields[0], 64); err != nil {
			t.Fatalf("line %d: invalid sample value %q: %v", lineNo+1, fields[0], err)
		}
		if len(fields) == 2 {
			if _, err := strconv.ParseInt(fields[1], 10, 64); err != nil {
				t.Fatalf("line %d: invalid timestamp %q: %v", lineNo+1, fields[1], err)
			}
		}
	}
}
