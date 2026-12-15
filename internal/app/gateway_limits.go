package app

import (
	"errors"

	"github.com/F31/liteAIG/internal/gateway/backpressure"
)

// newGatewayLimiter builds the process-wide data-plane admission limiter from
// Lite options. Zero values use the backpressure defaults; negative values are
// rejected at startup.
func newGatewayLimiter(options LiteOptions) (*backpressure.Limiter, error) {
	cfg := backpressure.DefaultConfig()
	if options.GatewayMaxConcurrent < 0 {
		return nil, errors.New("gateway max concurrent must not be negative")
	}
	if options.GatewayMaxConcurrent > 0 {
		cfg.MaxConcurrent = options.GatewayMaxConcurrent
	}
	if options.GatewayMaxQueue < 0 {
		return nil, errors.New("gateway max queue must not be negative")
	}
	if options.GatewayMaxQueue > 0 {
		cfg.MaxQueue = options.GatewayMaxQueue
	}
	if options.GatewayQueueTimeout < 0 {
		return nil, errors.New("gateway queue timeout must not be negative")
	}
	if options.GatewayQueueTimeout > 0 {
		cfg.QueueTimeout = options.GatewayQueueTimeout
	}
	return backpressure.New(cfg)
}

// newTenantBulkhead builds per-tenant/project/model concurrency isolation from
// Lite options. Zero values use backpressure defaults; negative values are
// rejected at startup.
func newTenantBulkhead(options LiteOptions) (*backpressure.KeyedLimiter, error) {
	cfg := backpressure.DefaultTenantKeyedConfig()
	if options.GatewayTenantMaxConcurrent < 0 {
		return nil, errors.New("gateway tenant max concurrent must not be negative")
	}
	if options.GatewayTenantMaxConcurrent > 0 {
		cfg.PerKey.MaxConcurrent = options.GatewayTenantMaxConcurrent
	}
	if options.GatewayTenantMaxQueue < 0 {
		return nil, errors.New("gateway tenant max queue must not be negative")
	}
	if options.GatewayTenantMaxQueue > 0 {
		cfg.PerKey.MaxQueue = options.GatewayTenantMaxQueue
	}
	if options.GatewayTenantQueueTimeout < 0 {
		return nil, errors.New("gateway tenant queue timeout must not be negative")
	}
	if options.GatewayTenantQueueTimeout > 0 {
		cfg.PerKey.QueueTimeout = options.GatewayTenantQueueTimeout
	}
	return backpressure.NewKeyed(cfg)
}
