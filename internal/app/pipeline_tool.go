package app

import (
	"context"

	"github.com/F31/liteAIG/internal/kernel"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

// admitTool applies the request-level admission stages (rate limit + budget
// reservation) to a tool/agent invocation, mirroring the model pipeline's
// PolicyCostPreflight stage so MCP/A2A traffic is governed like model traffic.
func (p *litePipeline) admitTool(request *kernel.RequestContext) error {
	if decision := p.limiter.Allow(request.TenantID(), request.ProjectID(), p.effectiveRatePolicy()); !decision.Allowed {
		return &kernelerrors.Error{Code: "RATE_LIMITED", Message: "rate limit exceeded", RequestID: request.RequestID, Retryable: true}
	}
	return p.reserveBudget(request)
}

func (p *litePipeline) finalizeTool(ctx context.Context, request *kernel.RequestContext, targetID string, response *interaction.UnifiedResponse, cause error) error {
	now := p.clock.Now()
	latency := now.Sub(request.ReceivedAt)
	var inputTokens, outputTokens int64
	if response != nil {
		inputTokens = response.Usage.InputTokens
		outputTokens = response.Usage.OutputTokens
	}
	outcome := "success"
	if cause != nil {
		outcome = outcomeForError(cause)
	}
	source := request.Source
	if request.Interaction != nil && request.Interaction.Protocol != "" {
		source = request.Interaction.Protocol
	}
	if source == "" {
		source = "gateway"
	}
	var agentID string
	if request.Interaction != nil && request.Interaction.Caller.Type == "agent" {
		agentID = request.Interaction.Caller.ID
	}
	return p.recordUsage(ctx, request, usageFacts{
		logicalModel: targetName(request.Request, targetID), deploymentID: targetID,
		outcome: outcome, usageSource: source,
		inputTokens: inputTokens, outputTokens: outputTokens,
		latency: latency, agentID: agentID,
		settle: cause == nil,
	})
}
