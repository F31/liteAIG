package app

import (
	"errors"

	"github.com/F31/liteAIG/internal/gateway/backpressure"
)

// newGatewayLimiter builds the process-wide data-plane admission limiter from
// Lite options. Zero values use the backpressure defaults; negative values are
// rejected at startup.
func newGatewayLimiter(options LiteOptions) (*backpressure.Limiter, error) {
	gateway := options.Gateway
	cfg := backpressure.DefaultConfig()
	if gateway.MaxConcurrent < 0 {
		return nil, errors.New("gateway max concurrent must not be negative")
	}
	if gateway.MaxConcurrent > 0 {
		cfg.MaxConcurrent = gateway.MaxConcurrent
	}
	if gateway.MaxQueue < 0 {
		return nil, errors.New("gateway max queue must not be negative")
	}
	if gateway.MaxQueue > 0 {
		cfg.MaxQueue = gateway.MaxQueue
	}
	if gateway.QueueTimeout < 0 {
		return nil, errors.New("gateway queue timeout must not be negative")
	}
	if gateway.QueueTimeout > 0 {
		cfg.QueueTimeout = gateway.QueueTimeout
	}
	return backpressure.New(cfg)
}

// newTenantBulkhead builds per-tenant/project/model concurrency isolation from
// Lite options. Zero values use backpressure defaults; negative values are
// rejected at startup.
func newTenantBulkhead(options LiteOptions) (*backpressure.KeyedLimiter, error) {
	gateway := options.Gateway
	cfg := backpressure.DefaultTenantKeyedConfig()
	if gateway.TenantMaxConcurrent < 0 {
		return nil, errors.New("gateway tenant max concurrent must not be negative")
	}
	if gateway.TenantMaxConcurrent > 0 {
		cfg.PerKey.MaxConcurrent = gateway.TenantMaxConcurrent
	}
	if gateway.TenantMaxQueue < 0 {
		return nil, errors.New("gateway tenant max queue must not be negative")
	}
	if gateway.TenantMaxQueue > 0 {
		cfg.PerKey.MaxQueue = gateway.TenantMaxQueue
	}
	if gateway.TenantQueueTimeout < 0 {
		return nil, errors.New("gateway tenant queue timeout must not be negative")
	}
	if gateway.TenantQueueTimeout > 0 {
		cfg.PerKey.QueueTimeout = gateway.TenantQueueTimeout
	}
	return backpressure.NewKeyed(cfg)
}
