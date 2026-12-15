package app

import (
	"encoding/json"
	"strings"

	"github.com/F31/liteAIG/internal/kernel/interaction"
	"github.com/F31/liteAIG/internal/tokenizer"
)

func (p *litePipeline) estimateTokens(request *interaction.UnifiedRequest) int64 {
	return estimateTokensWith(request, p.tokenizer)
}

func estimateTokensWith(request *interaction.UnifiedRequest, registry *tokenizer.Registry) int64 {
	if request == nil {
		return 1
	}
	estimate := int64(1)
	model := request.Model
	if request.Chat != nil {
		var chars int
		for _, msg := range request.Chat.Messages {
			chars += len(msg.Role) + len(msg.Content) + len(msg.ToolCallID)
			for _, call := range msg.ToolCalls {
				chars += len(call.Function.Name) + len(call.Function.Arguments)
			}
		}
		if len(request.Chat.Tools) > 0 {
			if bytes, err := json.Marshal(request.Chat.Tools); err == nil {
				chars += len(bytes)
			}
		}
		if chars > 0 {
			estimate += estimateFor(registry, model, chars)
		}
		if request.Chat.MaxOutputTokens != nil && *request.Chat.MaxOutputTokens > 0 {
			estimate += int64(*request.Chat.MaxOutputTokens)
		}
	}
	if request.Embedding != nil {
		for _, input := range request.Embedding.Inputs {
			estimate += estimateFor(registry, model, len(input))
		}
	}
	if request.Audio != nil {
		estimate += estimateFor(registry, model, len(request.Audio.Input)+len(request.Audio.Prompt)+len(request.Audio.Language))
	}
	if request.Tool != nil {
		estimate += estimateFor(registry, model, len(request.Tool.Name)+len(strings.TrimSpace(string(request.Tool.Arguments))))
	}
	return estimate
}

// estimateFor sizes a rune count to tokens using the registry when available,
// falling back to the legacy chars/4 heuristic so callers outside the pipeline
// keep deterministic behavior.
func estimateFor(registry *tokenizer.Registry, model string, runes int) int64 {
	if registry != nil {
		return registry.EstimateRunes(model, runes).Tokens
	}
	return int64((runes + 3) / 4)
}

func estimateContextTokensWith(request *interaction.UnifiedRequest, registry *tokenizer.Registry) int {
	if request == nil {
		return 0
	}
	var chars int
	switch {
	case request.Chat != nil:
		for _, message := range request.Chat.Messages {
			chars += len(message.Role) + len(message.Content) + len(message.ToolCallID)
			for _, call := range message.ToolCalls {
				chars += len(call.Function.Name) + len(call.Function.Arguments)
			}
		}
		if toolsBytes, err := json.Marshal(request.Chat.Tools); err == nil {
			chars += len(toolsBytes)
		}
		base := int(estimateFor(registry, request.Model, chars))
		if request.Chat.MaxOutputTokens != nil {
			return base + *request.Chat.MaxOutputTokens
		}
		return base
	case request.Embedding != nil:
		for _, input := range request.Embedding.Inputs {
			chars += len(input)
		}
	case request.Rerank != nil:
		chars += len(request.Rerank.Query)
		for _, document := range request.Rerank.Documents {
			chars += len(document)
		}
	case request.Audio != nil:
		chars += len(request.Audio.Data) + len(request.Audio.Prompt) + len(request.Audio.Language) + len(request.Audio.Input) + len(request.Audio.Instructions)
	case request.Batch != nil:
		chars += len(request.Batch.InputFileID) + len(request.Batch.Endpoint) + len(request.Batch.CompletionWindow)
	case request.File != nil:
		chars += len(request.File.ID)
	case request.Tool != nil:
		chars = len(request.Tool.Arguments) + len(request.Tool.Result)
	}
	return int(estimateFor(registry, request.Model, chars))
}
