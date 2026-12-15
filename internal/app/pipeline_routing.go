package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	controlconfig "github.com/F31/liteAIG/internal/controlplane/config"
	"github.com/F31/liteAIG/internal/gateway/execution"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/runtime"
	"github.com/F31/liteAIG/internal/resilience/circuit"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

func requiredCapabilities(request *interaction.UnifiedRequest) []string {
	if request == nil {
		return nil
	}
	// Image-bearing chat/responses are multimodal: only deployments that
	// declare vision may serve them, otherwise text-only models would be
	// selected and the provider call would fail.
	if request.HasImages() {
		return []string{controlconfig.CapabilityVision}
	}
	if request.Kind == interaction.RequestRerank {
		return []string{controlconfig.CapabilityRerank}
	}
	// A data-plane embedding request must reach an embedding-capable
	// deployment. The auxiliary semantic-cache embedder does not use this path
	// (it prefers then falls back in capabilityDeployment), so this constraint
	// does not affect cache lookups.
	if request.Kind == interaction.RequestEmbedding {
		return []string{controlconfig.CapabilityEmbedding}
	}
	if request.Kind == interaction.RequestAudio {
		if request.Audio != nil && request.Audio.Operation == interaction.AudioSpeech {
			return []string{controlconfig.CapabilitySpeech}
		}
		return []string{controlconfig.CapabilityAudio}
	}
	if request.Kind == interaction.RequestBatch || request.Kind == interaction.RequestFile {
		return []string{"batch"}
	}
	return nil
}

// routeHealth builds the per-deployment health map fed to routing. A
// deployment is unhealthy when its circuit is open or its recent rolling
// success rate collapsed; cold deployments with no observations yet fall back
// to an upstream provider probe when one is configured. Unknown deployments
// stay healthy (the circuit and probe remain the authoritative signals).
func (p *litePipeline) routeHealth(snapshot *runtime.TenantRuntimeSnapshot) map[string]bool {
	if snapshot == nil {
		return nil
	}
	health := map[string]bool{}
	now := p.clock.Now()
	for _, deployment := range snapshot.Deployments() {
		id := deployment.ID
		healthy := true
		if p.circuit != nil && p.circuit.Open(id, deployment.CredentialID) {
			healthy = false
		}
		if healthy && p.metrics != nil {
			if p.metrics.hasData(snapshot.TenantID, id, now) {
				if !p.metrics.healthy(snapshot.TenantID, id, now) {
					healthy = false
				}
			} else if p.probe != nil && deployment.Status == "enabled" {
				// No recent observations: read cached provider health; stale
				// entries refresh off the request path.
				if provider, ok := snapshot.Provider(deployment.ProviderID); ok {
					credential, credentialOK := snapshot.Credential(deployment.CredentialID)
					if !credentialOK || credential.Status != "enabled" {
						healthy = false
					} else {
						healthy = p.probe.Healthy(provider, credential)
					}
				}
			}
		}
		health[id] = healthy
	}
	return health
}

// warmHealth starts asynchronous provider probes for the active catalog so the
// first request does not pay cold-start probing latency.
func (p *litePipeline) warmHealth(snapshots []*runtime.TenantRuntimeSnapshot) {
	if p == nil || p.probe == nil {
		return
	}
	for _, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		for _, deployment := range snapshot.Deployments() {
			if deployment.Status != "enabled" {
				continue
			}
			provider, ok := snapshot.Provider(deployment.ProviderID)
			if !ok {
				continue
			}
			credential, ok := snapshot.Credential(deployment.CredentialID)
			if !ok || credential.Status != "enabled" {
				continue
			}
			p.probe.Healthy(provider, credential)
		}
	}
}

// recordRoutingMetrics feeds one completed request into the rolling routing
// window so the soft strategy scores with real latency/cost/success data.
func (p *litePipeline) recordRoutingMetrics(request *kernel.RequestContext, success bool) {
	if p.metrics == nil || request == nil {
		return
	}
	// begin was paired with the request in the execution stage; observe
	// completes it. When no deployment was selected (admission/guardrail
	// failures) there is nothing to record.
	if request.SelectedDeploymentID == "" {
		return
	}
	cost := 0.0
	if request.ProviderCost != nil {
		cost = *request.ProviderCost
	}
	cacheHitRatio := 0.0
	if request.Usage != nil && success {
		// Real cache_affinity source (§11.3): the share of input served from the
		// provider prompt cache, computed from the provider-reported usage.
		input := request.Usage.InputTokens
		if total := input + request.Usage.CacheReadTokens; total > 0 {
			cacheHitRatio = float64(request.Usage.CacheReadTokens) / float64(total)
		}
	}
	p.metrics.observe(request.TenantID(), request.SelectedDeploymentID, float64(request.Latency.Milliseconds()), cost, cacheHitRatio, success)
}

// conversationAffinityKey scopes a conversation to its tenant, project, model
// and session so sticky routing cannot cross tenants or models.
func conversationAffinityKey(req *kernel.RequestContext) string {
	if req == nil || req.Request == nil || req.Interaction == nil {
		return ""
	}
	session := strings.TrimSpace(req.Interaction.SessionID)
	if session == "" {
		session = strings.TrimSpace(req.Request.SessionID)
	}
	if session == "" {
		return ""
	}
	return req.TenantID() + "\x00" + req.ProjectID() + "\x00" + req.Request.Model + "\x00" + session
}

// planRoute builds the route plan, preferring the conversation's last
// successful deployment when it is still eligible (prompt-cache affinity).
// Weighted rendezvous hashes by the same conversation key so it is stable
// across turns, falling back to the request id when no session is present.
func (p *litePipeline) planRoute(ctx context.Context, req *kernel.RequestContext) (*routing.RoutePlan, error) {
	affinityKey := conversationAffinityKey(req)
	preferred := ""
	if affinityKey != "" && p.affinity != nil {
		preferred = p.affinity.Get(affinityKey)
	}
	var metrics map[string]routing.DeploymentMetrics
	if p.metrics != nil {
		metrics = p.metrics.snapshot(req.TenantID(), p.clock.Now())
	}
	var circuit routing.CircuitView
	if p.circuit != nil {
		circuit = p.circuit
	}
	var unavailable map[string]string
	if p.unavailable != nil && req.Snapshot != nil {
		deployments := req.Snapshot.Deployments()
		keys := make([]string, len(deployments))
		for i, deployment := range deployments {
			keys[i] = unavailableKey(req, deployment.ID)
		}
		if batch, ok := p.unavailable.(routing.UnavailableBatchReasoner); ok {
			reasons := batch.Reasons(keys)
			for i, deployment := range deployments {
				if reason := reasons[keys[i]]; reason != "" {
					if unavailable == nil {
						unavailable = map[string]string{}
					}
					unavailable[deployment.ID] = reason
				}
			}
		} else {
			for i, deployment := range deployments {
				if keys[i] == "" {
					continue
				}
				if reason, ok := p.unavailable.Reason(keys[i]); ok {
					if unavailable == nil {
						unavailable = map[string]string{}
					}
					unavailable[deployment.ID] = reason
				}
			}
		}
	}
	return p.planner.Plan(routing.Input{
		Snapshot:             req.Snapshot,
		Key:                  req.Key,
		LogicalModel:         req.Request.Model,
		ProjectID:            req.ProjectID(),
		RequestID:            req.RequestID,
		RoutingKey:           affinityKey,
		RequiredCapabilities: requiredCapabilities(req.Request),
		RequiresTools:        req.Request.Chat != nil && len(req.Request.Chat.Tools) > 0,
		ContextTokens:        estimateContextTokensWith(req.Request, p.tokenizer),
		Circuit:              circuit,
		Health:               p.routeHealth(req.Snapshot),
		Metrics:              metrics,
		PreferredDeployment:  preferred,
		Unavailable:          unavailable,
	})
}

func unavailableKey(req *kernel.RequestContext, deploymentID string) string {
	if req == nil || req.Snapshot == nil || deploymentID == "" {
		return ""
	}
	tenantID := req.TenantID()
	if tenantID == "" {
		tenantID = req.Snapshot.TenantID
	}
	return tenantID + "\x00" + strconv.FormatInt(req.Snapshot.Version, 10) + "\x00" + deploymentID
}

// recordUnavailable feeds deployment-scoped failures (no channel / model not
// found) into the short cooldown cache so the next route plan deprioritizes
// the broken deployment. A success clears any prior cooldown for that entry.
func (p *litePipeline) recordUnavailable(ctx context.Context, req *kernel.RequestContext, attempts []execution.Attempt) {
	if p == nil || p.unavailable == nil || req == nil {
		return
	}
	for _, attempt := range attempts {
		if attempt.DeploymentID == "" {
			continue
		}
		key := unavailableKey(req, attempt.DeploymentID)
		if attempt.Outcome == "success" {
			p.unavailable.Clear(key)
			continue
		}
		if !attempt.Unavailable {
			continue
		}
		reason := attempt.UnavailableReason
		if reason == "" {
			reason = "unavailable"
		}
		if p.unavailable.Mark(key, reason) {
			p.emitDeploymentUnavailable(ctx, req, attempt.DeploymentID, reason)
		}
	}
}

// breakerConfigFromSnapshot maps a published tenant circuit config onto the
// runtime circuit breaker. An empty config (MinSamples == 0) keeps the built-in
// defaults so a tenant that never set circuit parameters behaves as before.
func breakerConfigFromSnapshot(cc runtime.CircuitConfig) circuit.Config {
	if cc.MinSamples == 0 {
		return circuit.DefaultConfig()
	}
	def := circuit.DefaultConfig()
	cfg := circuit.Config{
		MinSamples:     cc.MinSamples,
		ErrorRate:      cc.ErrorRate,
		Cooldown:       time.Duration(cc.InitialCooldownMS) * time.Millisecond,
		CooldownFactor: cc.CooldownFactor,
		MaxCooldown:    time.Duration(cc.MaxCooldownMS) * time.Millisecond,
	}
	if cfg.ErrorRate <= 0 {
		cfg.ErrorRate = def.ErrorRate
	}
	if cfg.Cooldown <= 0 {
		cfg.Cooldown = def.Cooldown
	}
	if cfg.MaxCooldown <= 0 {
		cfg.MaxCooldown = cfg.Cooldown
	}
	return cfg
}
