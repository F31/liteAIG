// Package middleware provides a controlled, operator-registered hook chain for
// request and response transformations. It deliberately has no dynamic code
// loading: only hooks compiled into the binary and explicitly listed in the
// registration allowlist run. Each hook is isolated on a cloned payload with a
// per-hook timeout, panic recovery, and an explicit fail-open/fail-closed mode.
package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

type FailMode string

const (
	FailOpen   FailMode = "fail_open"
	FailClosed FailMode = "fail_closed"
)

const defaultTimeout = 2 * time.Second

type Phase string

const (
	PhaseRequest  Phase = "request"
	PhaseResponse Phase = "response"
)

// RequestHook may rewrite a request after admission and before guardrails.
type RequestHook interface {
	OnRequest(ctx context.Context, meta Meta, request *interaction.UnifiedRequest) error
}

// ResponseHook may rewrite a response after the built-in output guardrails.
// Response hooks run once on the assembled (non-stream or completed stream)
// response.
type ResponseHook interface {
	OnResponse(ctx context.Context, meta Meta, response *interaction.UnifiedResponse) error
}

// Meta is the immutable request context passed to hooks.
type Meta struct {
	RequestID, TenantID, ProjectID, SessionID, LogicalModel string
}

// Registration is the allowlist entry for one named hook.
type Registration struct {
	Name         string
	Timeout      time.Duration // <=0 uses the 2s default
	FailMode     FailMode      // empty defaults to fail_closed
	RequestHook  RequestHook
	ResponseHook ResponseHook
}

// Failure describes a hook failure without leaking hook internals or content.
type Failure struct {
	Hook, Phase, Reason string
	Mode                FailMode
	RequestID           string
	TenantID            string
	ProjectID           string
}

type Observer func(context.Context, Failure)

type boundHook struct {
	name         string
	timeout      time.Duration
	failMode     FailMode
	requestHook  RequestHook
	responseHook ResponseHook
}

// Chain is an immutable ordered hook chain.
type Chain struct {
	requests  []boundHook
	responses []boundHook
	observer  Observer
}

// NewChain validates registrations and builds the hook chain. No
// registrations yields (nil, nil), keeping the zero-config path cheap.
func NewChain(registrations []Registration) (*Chain, error) {
	if len(registrations) == 0 {
		return nil, nil
	}
	chain := &Chain{}
	seen := map[string]bool{}
	for _, registration := range registrations {
		name := strings.TrimSpace(registration.Name)
		if name == "" {
			return nil, errors.New("middleware name is required")
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate middleware name %q", name)
		}
		seen[name] = true
		if registration.RequestHook == nil && registration.ResponseHook == nil {
			return nil, fmt.Errorf("middleware %q has no hook", name)
		}
		if registration.Timeout < 0 {
			return nil, fmt.Errorf("middleware %q has negative timeout", name)
		}
		timeout := registration.Timeout
		if timeout == 0 {
			timeout = defaultTimeout
		}
		mode := registration.FailMode
		if mode == "" {
			mode = FailClosed
		}
		if mode != FailOpen && mode != FailClosed {
			return nil, fmt.Errorf("middleware %q has invalid fail mode %q", name, mode)
		}
		hook := boundHook{name: name, timeout: timeout, failMode: mode, requestHook: registration.RequestHook, responseHook: registration.ResponseHook}
		if hook.requestHook != nil {
			chain.requests = append(chain.requests, hook)
		}
		if hook.responseHook != nil {
			chain.responses = append(chain.responses, hook)
		}
	}
	return chain, nil
}

// SetObserver registers a redacted failure observer (used for audit events).
func (c *Chain) SetObserver(observer Observer) {
	if c != nil {
		c.observer = observer
	}
}

// Request runs the request hook chain in registration order.
func (c *Chain) Request(ctx context.Context, meta Meta, request *interaction.UnifiedRequest) (*interaction.UnifiedRequest, error) {
	if c == nil || len(c.requests) == 0 || request == nil {
		return request, nil
	}
	current, err := cloneRequest(request)
	if err != nil {
		return nil, err
	}
	for _, hook := range c.requests {
		candidate, err := cloneRequest(current)
		if err != nil {
			return nil, err
		}
		reason, err := invoke(ctx, hook.timeout, func(hookCtx context.Context) error {
			return hook.requestHook.OnRequest(hookCtx, meta, candidate)
		})
		if err != nil {
			ok, handledErr := c.fail(ctx, hook, meta, PhaseRequest, reason)
			if !ok {
				return nil, handledErr
			}
			continue
		}
		current = candidate
	}
	return current, nil
}

// Response runs the response hook chain in registration order.
func (c *Chain) Response(ctx context.Context, meta Meta, response *interaction.UnifiedResponse) (*interaction.UnifiedResponse, error) {
	if c == nil || len(c.responses) == 0 || response == nil {
		return response, nil
	}
	current, err := cloneResponse(response)
	if err != nil {
		return nil, err
	}
	for _, hook := range c.responses {
		candidate, err := cloneResponse(current)
		if err != nil {
			return nil, err
		}
		reason, err := invoke(ctx, hook.timeout, func(hookCtx context.Context) error {
			return hook.responseHook.OnResponse(hookCtx, meta, candidate)
		})
		if err != nil {
			ok, handledErr := c.fail(ctx, hook, meta, PhaseResponse, reason)
			if !ok {
				return nil, handledErr
			}
			continue
		}
		current = candidate
	}
	return current, nil
}

func (c *Chain) fail(ctx context.Context, hook boundHook, meta Meta, phase Phase, reason string) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if c.observer != nil {
		c.observer(ctx, Failure{
			Hook: hook.name, Phase: string(phase), Reason: reason, Mode: hook.failMode,
			RequestID: meta.RequestID, TenantID: meta.TenantID, ProjectID: meta.ProjectID,
		})
	}
	if hook.failMode == FailOpen {
		return true, nil
	}
	return false, &kernelerrors.Error{Code: "MIDDLEWARE_FAILED", Message: "middleware " + hook.name + " failed", RequestID: meta.RequestID}
}

// shortcut: Go goroutines cannot be preempted, so a timed-out hook may keep
// running on its discarded cloned payload; hooks must still honor ctx.
func invoke(ctx context.Context, timeout time.Duration, run func(context.Context) error) (string, error) {
	hookCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type outcome struct {
		reason string
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- outcome{reason: "panic", err: errors.New("hook panicked")}
			}
		}()
		if err := run(hookCtx); err != nil {
			done <- outcome{reason: "error", err: err}
			return
		}
		done <- outcome{}
	}()
	select {
	case result := <-done:
		return result.reason, result.err
	case <-hookCtx.Done():
		if ctx.Err() != nil {
			return "error", ctx.Err()
		}
		return "timeout", hookCtx.Err()
	}
}

func cloneRequest(request *interaction.UnifiedRequest) (*interaction.UnifiedRequest, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	var cloned interaction.UnifiedRequest
	if err := json.Unmarshal(data, &cloned); err != nil {
		return nil, err
	}
	return &cloned, nil
}

func cloneResponse(response *interaction.UnifiedResponse) (*interaction.UnifiedResponse, error) {
	data, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	var cloned interaction.UnifiedResponse
	if err := json.Unmarshal(data, &cloned); err != nil {
		return nil, err
	}
	return &cloned, nil
}
