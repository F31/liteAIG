package app

import (
	"context"

	"github.com/F31/liteAIG/internal/access/params"
	"github.com/F31/liteAIG/internal/gateway/guardrail"
	gatewaymiddleware "github.com/F31/liteAIG/internal/gateway/middleware"
	"github.com/F31/liteAIG/internal/guardrail/groundedness"
	"github.com/F31/liteAIG/internal/guardrail/judge"
	"github.com/F31/liteAIG/internal/kernel"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	routing "github.com/F31/liteAIG/internal/routing/model"
)

// groundednessFor builds a deterministic groundedness checker from the
// compiled policy (nil when the checkpoint is disabled).
func (p *litePipeline) groundednessFor(policy *guardrail.Policy) groundedness.Checker {
	if !policy.GroundednessEnabled() {
		return nil
	}
	return groundedness.NewOverlapChecker(policy.GroundednessMinOverlap())
}

// judgeFor builds a bound LLM judge from the compiled policy (nil when the
// checkpoint is disabled or no resolver is available).
func (p *litePipeline) judgeFor(request *kernel.RequestContext, policy *guardrail.Policy) judge.Judge {
	if !policy.JudgeEnabled() || p.judge == nil || request == nil {
		return nil
	}
	return &boundJudge{inner: p.judge, snapshot: request.Snapshot, request: request, model: policy.JudgeModel()}
}

// streamGuardFor builds the three-tier streaming guard for a request from the
// tenant guardrail policy, or nil when no streaming guard is configured (no
// guardrail rules to police). Layer 3 (shadow) stays disabled until an external
// provider is wired.
func (p *litePipeline) streamGuardFor(request *kernel.RequestContext, policy *guardrail.Policy) *guardrail.StreamGuard {
	if request == nil || request.Snapshot == nil || !policy.HasRules() {
		return nil
	}
	return guardrail.NewStreamGuard(guardrail.StreamGuardConfig{
		Engine:           policy.Engine(),
		Shadow:           policy.Shadow(),
		OnMatch:          recordGuardrailMatch,
		External:         p.externalGuardrail,
		ExternalFailMode: p.externalFailMode,
		SecurityEvents:   nil,
		Sink:             p.events,
		IDs:              p.ids,
		Clock:            p.clock,
		TenantID:         request.TenantID(),
		ProjectID:        request.ProjectID(),
		RequestID:        request.RequestID,
		SnapshotVersion:  request.SnapshotVersion(),
	})
}

func middlewareMeta(req *kernel.RequestContext) gatewaymiddleware.Meta {
	meta := gatewaymiddleware.Meta{}
	if req == nil {
		return meta
	}
	meta.RequestID = req.RequestID
	meta.TenantID = req.TenantID()
	meta.ProjectID = req.ProjectID()
	if req.Request != nil {
		meta.LogicalModel = req.Request.Model
		meta.SessionID = req.Request.SessionID
	}
	if req.Interaction != nil {
		if meta.SessionID == "" {
			meta.SessionID = req.Interaction.SessionID
		}
	}
	return meta
}

func (p *litePipeline) runRequestMiddleware(ctx context.Context, req *kernel.RequestContext) error {
	if p == nil || p.middleware == nil || req == nil || req.Request == nil {
		return nil
	}
	updated, err := p.middleware.Request(ctx, middlewareMeta(req), req.Request)
	if err != nil {
		return err
	}
	if updated != nil {
		req.Request = updated
	}
	return nil
}

func (p *litePipeline) runResponseMiddleware(ctx context.Context, req *kernel.RequestContext) error {
	if p == nil || p.middleware == nil || req == nil || req.Response == nil {
		return nil
	}
	updated, err := p.middleware.Response(ctx, middlewareMeta(req), req.Response)
	if err != nil {
		return err
	}
	if updated != nil {
		req.Response = updated
	}
	return nil
}

// applyParameterCompatibility enforces the selected provider's parameter
// compatibility policy: strict rejects unsupported extras/fields, permissive
// drops them and records a warning event instead of forwarding them blindly.
func (p *litePipeline) applyParameterCompatibility(ctx context.Context, req *kernel.RequestContext, plan *routing.RoutePlan) error {
	if req == nil || req.Request == nil || req.Snapshot == nil || plan == nil || plan.Selected() == "" {
		return nil
	}
	deployment, ok := req.Snapshot.Deployment(plan.Selected())
	if !ok {
		return nil
	}
	provider, ok := req.Snapshot.Provider(deployment.ProviderID)
	if !ok || provider.ParameterMode == "" {
		return nil
	}
	filtered, warnings, err := params.ApplyRequest(req.Request, provider.Type, provider.SupportedParameters, provider.PassthroughParameters, interaction.ParameterMode(provider.ParameterMode))
	if err != nil {
		return &kernelerrors.Error{Code: "UNSUPPORTED_PARAMETER", Message: err.Error(), RequestID: req.RequestID}
	}
	if filtered != nil {
		req.Request = filtered
	}
	if len(warnings) > 0 {
		p.emitParameterWarnings(ctx, req, warnings)
	}
	return nil
}
