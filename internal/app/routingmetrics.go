// Rolling per-deployment routing metrics (Stage 10): the Lite pipeline feeds
// observed latency/cost/success per selected deployment into a process-local
// 1-minute window. The soft routing strategy then scores candidates from real
// observations instead of degenerate flat values. EWMA smoothing (spec §8.2)
// keeps the signal stable across single-request spikes.
package app

import (
	"sort"
	"sync"
	"time"

	"github.com/F31/liteAIG/internal/kernel/contracts"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

// metricsWindow is how long observations are retained. Past the window a
// deployment falls back to no-data scoring (priority order).
const (
	metricsWindow             = time.Minute
	routingMetricsExportLimit = 4096
)

var routingLatencyBuckets = []float64{5, 10, 25, 50, 75, 100, 150, 250, 500, 1000, 2500, 5000, 10000, 30000, 60000, 300000}

// deploymentStats is one deployment's rolling observation window.
type deploymentStats struct {
	latencyEWMA      float64
	latencyHistogram []uint64
	latencySamples   uint64
	costEWMA         float64
	cacheAffinity    float64 // EWMA of prompt-cache hit ratio (0..1), higher is better
	success          int64   // completed (non-error) requests
	failed           int64   // errored requests
	recoveryRun      int     // consecutive successes since the last failure
	inflight         int64   // currently executing requests (load)
	last             time.Time
}

// routingMetrics holds per-deployment rolling observations.
type deploymentMetricKey struct {
	tenantID     string
	deploymentID string
}

type routingMetrics struct {
	clock            contracts.Clock
	mu               sync.Mutex
	stats            map[deploymentMetricKey]*deploymentStats
	window           time.Duration
	failureThreshold float64
	minSamples       int
	recoverySamples  int
	exportLimit      int
	latencyBuckets   []float64
}

func newRoutingMetrics(clock contracts.Clock) *routingMetrics {
	return &routingMetrics{
		clock: clock, stats: map[deploymentMetricKey]*deploymentStats{},
		window: metricsWindow, failureThreshold: 0.5, minSamples: 3, recoverySamples: 5,
		exportLimit: routingMetricsExportLimit, latencyBuckets: routingLatencyBuckets,
	}
}

// begin marks a request as in-flight for a deployment (load signal).
func (m *routingMetrics) begin(tenantID, deploymentID string) {
	m.mu.Lock()
	state := m.stateLocked(tenantID, deploymentID)
	state.inflight++
	m.mu.Unlock()
}

// observe records one completed request. latencyMS, cost, and cacheHitRatio
// feed the EWMAs; success marks whether the request completed without an
// error. cacheHitRatio is the prompt-cache hit share (0..1) reported by the
// provider for the request, the real cache_affinity source that the soft
// routing score prefers (§11.3).
func (m *routingMetrics) observe(tenantID, deploymentID string, latencyMS, cost, cacheHitRatio float64, success bool) {
	m.mu.Lock()
	state := m.stateLocked(tenantID, deploymentID)
	if state.inflight > 0 {
		state.inflight--
	}
	prior := state.success + state.failed
	if success {
		state.success++
		state.recoveryRun++
	} else {
		state.failed++
		state.recoveryRun = 0
	}
	// EWMA with a short half-life (~10 samples) so the metric reacts to recent
	// traffic while damping single-request noise. The first observation seeds
	// the EMA directly to avoid a cold-start underweight.
	const alpha = 0.3
	if prior == 0 {
		state.latencyEWMA = latencyMS
		state.costEWMA = cost
		state.cacheAffinity = cacheHitRatio
	} else {
		state.latencyEWMA = alpha*latencyMS + (1-alpha)*state.latencyEWMA
		state.costEWMA = alpha*cost + (1-alpha)*state.costEWMA
		state.cacheAffinity = alpha*cacheHitRatio + (1-alpha)*state.cacheAffinity
	}
	if state.latencyHistogram == nil {
		state.latencyHistogram = make([]uint64, len(m.latencyBuckets)+1)
	}
	bucket := len(m.latencyBuckets)
	for i, upper := range m.latencyBuckets {
		if latencyMS <= upper {
			bucket = i
			break
		}
	}
	state.latencyHistogram[bucket]++
	state.latencySamples++
	state.last = m.clock.Now()
	m.mu.Unlock()
}

func (m *routingMetrics) stateLocked(tenantID, deploymentID string) *deploymentStats {
	key := deploymentMetricKey{tenantID: tenantID, deploymentID: deploymentID}
	state := m.stats[key]
	if state == nil {
		state = &deploymentStats{}
		m.stats[key] = state
	}
	return state
}

// snapshot renders the current rolling window into the routing input. Stale
// windows are dropped so a deployment that went quiet falls back to defaults.
func (m *routingMetrics) snapshot(tenantID string, now time.Time) map[string]routing.DeploymentMetrics {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := map[string]routing.DeploymentMetrics{}
	for key, state := range m.stats {
		if now.Sub(state.last) > m.window {
			delete(m.stats, key)
			continue
		}
		if key.tenantID != tenantID {
			continue
		}
		id := key.deploymentID
		// Load is the normalized share of the window a deployment spent busy
		// (0 idle .. 1 saturated). It is a relative signal: soft scoring
		// normalizes again across candidates.
		total := state.success + state.failed
		load := 0.0
		if total > 0 {
			load = float64(state.failed) / float64(total)
		}
		if state.inflight > 0 {
			load = 1.0 // actively executing
		}
		result[id] = routing.DeploymentMetrics{
			LatencyMS:     state.latencyEWMA,
			P99LatencyMS:  approximateP99(state.latencyHistogram, state.latencySamples, m.latencyBuckets),
			Cost:          state.costEWMA,
			Load:          load,
			CacheAffinity: state.cacheAffinity,
		}
	}
	return result
}

// RoutingMetricSample is one deployment's current adaptive-routing window,
// rendered for the admin Prometheus endpoint.
type RoutingMetricSample struct {
	TenantID      string
	DeploymentID  string
	Success       uint64
	Failed        uint64
	Inflight      int64
	LatencyMS     float64
	P99LatencyMS  float64
	Cost          float64
	CacheAffinity float64
}

func (m *routingMetrics) export(now time.Time) ([]RoutingMetricSample, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var samples []RoutingMetricSample
	for key, state := range m.stats {
		if now.Sub(state.last) > m.window {
			delete(m.stats, key)
			continue
		}
		samples = append(samples, RoutingMetricSample{
			TenantID: key.tenantID, DeploymentID: key.deploymentID,
			Success: uint64(state.success), Failed: uint64(state.failed), Inflight: state.inflight,
			LatencyMS: state.latencyEWMA, P99LatencyMS: approximateP99(state.latencyHistogram, state.latencySamples, m.latencyBuckets),
			Cost: state.costEWMA, CacheAffinity: state.cacheAffinity,
		})
	}
	sort.Slice(samples, func(i, j int) bool {
		if samples[i].TenantID == samples[j].TenantID {
			return samples[i].DeploymentID < samples[j].DeploymentID
		}
		return samples[i].TenantID < samples[j].TenantID
	})
	limit := m.exportLimit
	if limit <= 0 {
		limit = routingMetricsExportLimit
	}
	dropped := 0
	if len(samples) > limit {
		dropped = len(samples) - limit
		samples = samples[:limit]
	}
	return samples, dropped
}

func approximateP99(histogram []uint64, samples uint64, buckets []float64) float64 {
	if samples == 0 || len(histogram) == 0 || len(buckets) == 0 {
		return 0
	}
	target := 0.99 * float64(samples)
	var cumulative uint64
	for i, count := range histogram {
		cumulative += count
		if float64(cumulative) >= target {
			if i < len(buckets) {
				return buckets[i]
			}
			return buckets[len(buckets)-1]
		}
	}
	return buckets[len(buckets)-1]
}

// healthy reports whether a deployment's rolling window shows enough recent
// success to route to it. Deployments with no observations are healthy
// (unknown, not guilty).
func (m *routingMetrics) healthy(tenantID, id string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.stats[deploymentMetricKey{tenantID: tenantID, deploymentID: id}]
	if state == nil || now.Sub(state.last) > m.window {
		return true
	}
	total := state.success + state.failed
	if total < int64(m.minSamples) {
		// Too few samples: trust the probe/circuit, not the noise.
		return true
	}
	if state.recoveryRun >= m.recoverySamples {
		// Sustained recovery clears a prior failure burst before the whole
		// window ages out; a single new failure resets this streak.
		return true
	}
	return float64(state.failed)/float64(total) <= m.failureThreshold
}

// hasData reports whether the deployment has a recent observation in the
// rolling window. Cold deployments (no data yet) fall back to probe-driven
// health instead of a confidence-based verdict.
func (m *routingMetrics) hasData(tenantID, id string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.stats[deploymentMetricKey{tenantID: tenantID, deploymentID: id}]
	if state == nil {
		return false
	}
	return now.Sub(state.last) <= m.window
}
