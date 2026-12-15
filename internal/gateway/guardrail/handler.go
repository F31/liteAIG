// Package guardrail adapts deterministic guards to fixed input/output stages.
package guardrail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	guardraildomain "github.com/F31/liteAIG/internal/guardrail"
	"github.com/F31/liteAIG/internal/guardrail/builtin"
	"github.com/F31/liteAIG/internal/guardrail/groundedness"
	"github.com/F31/liteAIG/internal/guardrail/judge"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	kernelerrors "github.com/F31/liteAIG/internal/kernel/errors"
	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/kernel/pipeline"
	"github.com/F31/liteAIG/internal/tenancy"
)

type Handler struct {
	Policy         *Policy
	Output         bool
	Sink           contracts.EventSink
	IDs            contracts.IDGenerator
	Clock          contracts.Clock
	SecurityEvents guardraildomain.SecurityEventStore

	// Optional advanced output checkpoints (Phase 4 groundedness/judge).
	Groundedness groundedness.Checker
	Judge        judge.Judge
	Action       string // block|mark|retroactive
	// Masker is the per-request reversible masking state. Input applies
	// placeholders; output restores originals before other output checks.
	Masker *Masker
	// OnMatch reports one rule match for metrics/observability. shadow is true
	// when the match was observed but not enforced.
	OnMatch func(shadow bool, action string)
}

func (h Handler) policyFor(request *kernel.RequestContext) (*Policy, error) {
	if h.Policy != nil {
		return h.Policy, nil
	}
	if request != nil && request.Snapshot != nil {
		return CompilePolicy(request.Snapshot, nil)
	}
	return nil, errors.New("guardrail handler is not configured")
}

func (h Handler) Handle(ctx context.Context, request *kernel.RequestContext) (pipeline.Directive, error) {
	if request == nil {
		return pipeline.Continue, errors.New("guardrail handler is not configured")
	}
	policy, err := h.policyFor(request)
	if err != nil {
		return pipeline.Continue, err
	}
	engine := policy.Engine()
	if engine == nil {
		return pipeline.Continue, errors.New("guardrail engine is not configured")
	}
	shadow := policy.Shadow()
	if h.Output {
		if h.Masker != nil && !shadow && request.Response != nil {
			if request.Response.ToolResult != nil {
				request.Response.ToolResult.Content = h.Masker.Restore(request.Response.ToolResult.Content)
			}
			for i := range request.Response.Choices {
				request.Response.Choices[i].Message.Content = h.Masker.Restore(request.Response.Choices[i].Message.Content)
				for j := range request.Response.Choices[i].Message.ToolCalls {
					call := &request.Response.Choices[i].Message.ToolCalls[j]
					call.Function.Arguments = h.Masker.Restore(call.Function.Arguments)
				}
			}
		}
		if request.Response != nil && request.Response.ToolResult != nil {
			result := h.evaluate(engine, request.Response.ToolResult.Content, shadow)
			request.Response.ToolResult.Content = result.Content
			request.Response.ToolResult.Provenance = interaction.Provenance{Source: "tool_result", Trusted: false}
			if err := h.handleMatches(ctx, request, result, shadow); err != nil {
				return pipeline.Continue, err
			}
		}
		if request.Response == nil {
			return pipeline.Continue, nil
		}
		for i := range request.Response.Choices {
			result := h.evaluate(engine, request.Response.Choices[i].Message.Content, shadow)
			request.Response.Choices[i].Message.Content = result.Content
			if err := h.handleMatches(ctx, request, result, shadow); err != nil {
				return pipeline.Continue, err
			}
			// Tool Call Guard: model-generated arguments are untrusted. A
			// redact match escalates to a block because splicing arguments
			// would break the JSON the client must parse.
			for _, call := range request.Response.Choices[i].Message.ToolCalls {
				if call.Function.Arguments == "" {
					continue
				}
				if result := h.evaluate(engine, call.Function.Arguments, shadow); len(result.Matches) > 0 {
					if err := h.handleMatches(ctx, request, result, shadow); err != nil {
						return pipeline.Continue, err
					}
					if !shadow {
						return pipeline.Continue, &kernelerrors.Error{Code: "OUTPUT_GUARDRAIL_BLOCKED", Message: "tool call arguments blocked by policy", RequestID: request.RequestID}
					}
				}
			}
		}
		if err := h.checkpointAdvanced(ctx, request, shadow); err != nil {
			return pipeline.Continue, err
		}
		return pipeline.Continue, nil
	}
	if request.Request != nil && request.Request.Tool != nil && request.Request.Tool.Result != "" {
		result := h.evaluate(engine, request.Request.Tool.Result, shadow)
		request.Request.Tool.Result = result.Content
		request.Request.Tool.Provenance = interaction.Provenance{Source: "tool_result", Trusted: false}
		if err := h.handleMatches(ctx, request, result, shadow); err != nil {
			return pipeline.Continue, err
		}
		if maskM, err := h.maskText(ctx, request, request.Request.Tool.Result, shadow); err != nil {
			return pipeline.Continue, err
		} else {
			request.Request.Tool.Result = maskM
		}
	}
	if request.Request != nil && request.Request.File != nil && request.Request.File.Operation == "upload" && len(request.Request.File.Data) > 0 {
		result := h.evaluate(engine, string(request.Request.File.Data), shadow)
		request.Request.File.Data = []byte(result.Content)
		if err := h.handleMatches(ctx, request, result, shadow); err != nil {
			return pipeline.Continue, err
		}
		if maskM, err := h.maskText(ctx, request, string(request.Request.File.Data), shadow); err != nil {
			return pipeline.Continue, err
		} else {
			request.Request.File.Data = []byte(maskM)
		}
	}
	if request.Request == nil || request.Request.Chat == nil {
		return pipeline.Continue, nil
	}
	for i := range request.Request.Chat.Messages {
		result := h.evaluate(engine, request.Request.Chat.Messages[i].Content, shadow)
		request.Request.Chat.Messages[i].Content = result.Content
		if err := h.handleMatches(ctx, request, result, shadow); err != nil {
			return pipeline.Continue, err
		}
		if maskM, err := h.maskText(ctx, request, request.Request.Chat.Messages[i].Content, shadow); err != nil {
			return pipeline.Continue, err
		} else {
			request.Request.Chat.Messages[i].Content = maskM
		}
		// Echoed assistant tool calls (model-generated in an earlier turn)
		// are untrusted input; arguments are scanned but never redacted in
		// place, because splicing would break the JSON history.
		for callIndex := range request.Request.Chat.Messages[i].ToolCalls {
			call := &request.Request.Chat.Messages[i].ToolCalls[callIndex]
			if call.Function.Arguments == "" {
				continue
			}
			if result := h.evaluate(engine, call.Function.Arguments, shadow); len(result.Matches) > 0 {
				if err := h.handleMatches(ctx, request, result, shadow); err != nil {
					return pipeline.Continue, err
				}
				if !shadow {
					return pipeline.Continue, &kernelerrors.Error{Code: "GUARDRAIL_BLOCKED", Message: "tool call arguments blocked by policy", RequestID: request.RequestID}
				}
			}
			if maskM, err := h.maskText(ctx, request, call.Function.Arguments, shadow); err != nil {
				return pipeline.Continue, err
			} else {
				call.Function.Arguments = maskM
			}
		}
	}
	return pipeline.Continue, nil
}

// maskText replaces mask-rule matches with placeholders and records match
// metadata without the original values.
func (h Handler) maskText(ctx context.Context, request *kernel.RequestContext, content string, shadow bool) (string, error) {
	if h.Masker == nil || content == "" {
		return content, nil
	}
	masked, matches := h.Masker.Mask(content)
	if shadow {
		for i := range matches {
			matches[i].Action = "shadow:" + matches[i].Action
		}
	}
	if len(matches) > 0 {
		if err := h.handleMatches(ctx, request, builtin.Result{Content: masked, Matches: matches}, shadow); err != nil {
			return "", err
		}
	}
	if shadow {
		return content, nil
	}
	return masked, nil
}

func (h Handler) evaluate(engine *builtin.Engine, content string, shadow bool) builtin.Result {
	result := engine.Evaluate(content)
	if !shadow {
		return result
	}
	result.Content = content
	result.Blocked = false
	for i := range result.Matches {
		result.Matches[i].Action = "shadow:" + result.Matches[i].Action
	}
	return result
}
func (h Handler) handleMatches(ctx context.Context, request *kernel.RequestContext, result builtin.Result, shadow bool) error {
	for _, match := range result.Matches {
		if h.OnMatch != nil {
			h.OnMatch(shadow, strings.TrimPrefix(match.Action, "shadow:"))
		}
		if h.IDs != nil && h.Clock != nil && (h.Sink != nil || h.SecurityEvents != nil) {
			id, _ := h.IDs.New()
			now := h.Clock.Now()
			if h.Sink != nil {
				_ = h.Sink.Emit(ctx, contracts.DomainEvent{ID: id, Kind: "guardrail.match", OccurredAt: now, TenantID: request.Interaction.TenantID, ProjectID: request.Interaction.ProjectID, RequestID: request.RequestID, Attributes: map[string]string{"rule_id": match.RuleID, "action": match.Action, "content_hash": match.ContentHash}})
			}
			if h.SecurityEvents != nil {
				if err := h.SecurityEvents.Create(ctx, tenancy.TenantScope{TenantID: request.Interaction.TenantID}, guardraildomain.SecurityEvent{ID: id, TenantID: request.Interaction.TenantID, ProjectID: request.Interaction.ProjectID, RequestID: request.RequestID, PolicyID: "compiled", RuleID: match.RuleID, Action: match.Action, ContentHash: match.ContentHash, SnapshotVersion: request.SnapshotVersion(), OccurredAt: now}); err != nil {
					return err
				}
			}
		}
		if result.Blocked {
			return &kernelerrors.Error{Code: "GUARDRAIL_BLOCKED", Message: "content blocked by policy", RequestID: request.RequestID}
		}
	}
	return nil
}

// checkpointAdvanced runs the optional Groundedness and LLM-as-Judge checkpoints
// on the combined response content and applies the configured action. Evidence
// is redacted (content hash + reason), never raw response bodies.
func (h Handler) checkpointAdvanced(ctx context.Context, request *kernel.RequestContext, shadow bool) error {
	if h.Groundedness == nil && h.Judge == nil || request == nil || request.Response == nil {
		return nil
	}
	combined := ""
	for _, choice := range request.Response.Choices {
		combined += choice.Message.Content + "\n"
	}
	contextText := ""
	if request.Request != nil && request.Request.Chat != nil {
		for _, message := range request.Request.Chat.Messages {
			contextText += message.Content + "\n"
		}
	}
	failed := ""
	if h.Groundedness != nil {
		if verdict, err := h.Groundedness.Check(ctx, combined, contextText); err == nil && !verdict.Passed {
			failed = "groundedness:" + verdict.Reason
		}
	}
	if failed == "" && h.Judge != nil {
		if result, err := h.Judge.Verdict(ctx, combined, "output safety/quality"); err == nil && !result.Passed {
			failed = "judge:" + result.Reason
		}
	}
	if failed == "" {
		return nil
	}
	hash := sha256.Sum256([]byte(combined))
	contentHash := hex.EncodeToString(hash[:])
	action := h.Action
	if h.OnMatch != nil {
		metricAction := h.Action
		if metricAction == "" {
			metricAction = "advanced"
		}
		h.OnMatch(shadow, metricAction)
	}
	if shadow {
		action = "shadow:" + action
	} else if h.Action == "block" {
		return &kernelerrors.Error{Code: "OUTPUT_GUARDRAIL_BLOCKED", Message: "output failed advanced guardrail", RequestID: request.RequestID}
	}
	if h.IDs != nil && h.Clock != nil && (h.Sink != nil || h.SecurityEvents != nil) {
		id, _ := h.IDs.New()
		now := h.Clock.Now()
		if h.SecurityEvents != nil {
			_ = h.SecurityEvents.Create(ctx, tenancy.TenantScope{TenantID: request.Interaction.TenantID}, guardraildomain.SecurityEvent{ID: id, TenantID: request.Interaction.TenantID, ProjectID: request.Interaction.ProjectID, RequestID: request.RequestID, PolicyID: "advanced", RuleID: failed, Action: action, ContentHash: contentHash, SnapshotVersion: request.SnapshotVersion(), OccurredAt: now})
		}
	}
	return nil
}

var _ pipeline.Handler = Handler{}
