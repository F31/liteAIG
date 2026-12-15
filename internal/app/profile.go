package app

import (
	"fmt"
	"os"
	"strings"
)

// Profile selects the product capability envelope wired by the composition root.
type Profile string

const (
	ProfileLite       Profile = "lite"
	ProfileStandard   Profile = "standard"
	ProfileEnterprise Profile = "enterprise"
)

// Capability is a product capability gated by a Profile.
type Capability string

const (
	CapabilityCoreGovernance    Capability = "core_governance"
	CapabilityGuardrails        Capability = "guardrails"
	CapabilityFinOps            Capability = "finops"
	CapabilityConfigLifecycle   Capability = "config_lifecycle"
	CapabilityMCPAgent          Capability = "mcp_a2a"
	CapabilityPostgresRLS       Capability = "postgres_rls"
	CapabilityRedisCoordination Capability = "redis_coordination"
	CapabilitySplitPlane        Capability = "split_plane"
	CapabilityDynamicCatalog    Capability = "dynamic_catalog"
	CapabilityObservability     Capability = "observability"
	CapabilitySSO               Capability = "sso"
	CapabilityFederation        Capability = "federation"
	CapabilityDisasterRecovery  Capability = "disaster_recovery"
	CapabilityAdvancedRetention Capability = "advanced_retention"
	CapabilityAdvancedEvidence  Capability = "advanced_evidence"
	CapabilityShadowLayer3      Capability = "shadow_layer3"
	CapabilityCanaryFeedback    Capability = "canary_feedback"
)

var profileCapabilities = map[Profile][]Capability{
	ProfileLite: {
		CapabilityCoreGovernance,
		CapabilityGuardrails,
		CapabilityFinOps,
		CapabilityConfigLifecycle,
		CapabilityMCPAgent,
	},
	ProfileStandard: {
		CapabilityCoreGovernance,
		CapabilityGuardrails,
		CapabilityFinOps,
		CapabilityConfigLifecycle,
		CapabilityMCPAgent,
		CapabilityPostgresRLS,
		CapabilityRedisCoordination,
		CapabilitySplitPlane,
		CapabilityDynamicCatalog,
		CapabilityObservability,
	},
	ProfileEnterprise: {
		CapabilityCoreGovernance,
		CapabilityGuardrails,
		CapabilityFinOps,
		CapabilityConfigLifecycle,
		CapabilityMCPAgent,
		CapabilityPostgresRLS,
		CapabilityRedisCoordination,
		CapabilitySplitPlane,
		CapabilityDynamicCatalog,
		CapabilityObservability,
		CapabilitySSO,
		CapabilityFederation,
		CapabilityDisasterRecovery,
		CapabilityAdvancedRetention,
		CapabilityAdvancedEvidence,
		CapabilityShadowLayer3,
		CapabilityCanaryFeedback,
	},
}

// ParseProfile parses a profile name. An empty value selects the default lite profile.
func ParseProfile(value string) (Profile, error) {
	profile := Profile(strings.ToLower(strings.TrimSpace(value)))
	if profile == "" {
		return ProfileLite, nil
	}
	if _, ok := profileCapabilities[profile]; !ok {
		return "", fmt.Errorf("invalid profile %q: expected lite, standard, or enterprise", value)
	}
	return profile, nil
}

// Allows reports whether the profile enables the capability.
func (p Profile) Allows(capability Capability) bool {
	for _, candidate := range profileCapabilities[p] {
		if candidate == capability {
			return true
		}
	}
	return false
}

// Capabilities returns the enabled capabilities in stable profile order.
func (p Profile) Capabilities() []string {
	values := profileCapabilities[p]
	result := make([]string, len(values))
	for i, capability := range values {
		result[i] = string(capability)
	}
	return result
}

func validateProfileOptions(profile Profile, options LiteOptions) error {
	if isPostgresDSN(options.DSN) && !profile.Allows(CapabilityPostgresRLS) {
		return fmt.Errorf("profile %s does not allow PostgreSQL; use --profile=standard", profile)
	}
	if options.CoordinatorURL != "" && !profile.Allows(CapabilityRedisCoordination) {
		return fmt.Errorf("profile %s does not allow --coordinator; use --profile=standard", profile)
	}
	if !profile.Allows(CapabilitySplitPlane) && (options.BundleSigner != nil || options.BundleToken != "" || options.ControlURL != "" || options.BundlePublicKeyHex != "") {
		return fmt.Errorf("profile %s does not allow split-plane RuntimeBundle settings; use --profile=standard", profile)
	}
	if options.DynamicCatalogURL != "" && !profile.Allows(CapabilityDynamicCatalog) {
		return fmt.Errorf("profile %s does not allow a dynamic catalog feed; use --profile=standard", profile)
	}
	hasOTLP := options.OTLPTracesEndpoint != "" || options.OTLPMetricsEndpoint != "" || options.OTLPLogsEndpoint != "" ||
		os.Getenv("LITEAIG_OTLP_TRACES_ENDPOINT") != "" || os.Getenv("LITEAIG_OTLP_ENDPOINT") != "" ||
		os.Getenv("LITEAIG_OTLP_METRICS_ENDPOINT") != "" || os.Getenv("LITEAIG_OTLP_LOGS_ENDPOINT") != ""
	hasAnalytics := options.Analytics != nil && options.Analytics.BaseURL != ""
	if (hasOTLP || hasAnalytics) && !profile.Allows(CapabilityObservability) {
		return fmt.Errorf("profile %s does not allow OTLP or analytics sinks; use --profile=standard", profile)
	}
	if options.OIDC != nil && options.OIDC.Issuer != "" && !profile.Allows(CapabilitySSO) {
		return fmt.Errorf("profile %s does not allow OIDC SSO; use --profile=enterprise", profile)
	}
	if options.ExternalGuardrailURL != "" && !profile.Allows(CapabilityShadowLayer3) {
		return fmt.Errorf("profile %s does not allow the external Layer 3 shadow guard; use --profile=enterprise", profile)
	}
	return nil
}
