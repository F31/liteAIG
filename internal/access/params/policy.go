// Package params applies Project parameter compatibility policy before routing.
package params

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/F31/liteAIG/internal/kernel/interaction"
)

type UnsupportedParameterError struct{ Name string }

func (e *UnsupportedParameterError) Error() string {
	return fmt.Sprintf("UNSUPPORTED_PARAMETER: %s", e.Name)
}

func Filter(input map[string]json.RawMessage, support interaction.ParameterSupport, mode interaction.ParameterMode) (map[string]json.RawMessage, []interaction.ParameterWarning, error) {
	output := make(map[string]json.RawMessage)
	var warnings []interaction.ParameterWarning
	for name, value := range input {
		if support.Supported[name] || support.PassthroughAllowlist[name] {
			output[name] = append(json.RawMessage(nil), value...)
			continue
		}
		if mode == interaction.ParametersStrict {
			return nil, nil, &UnsupportedParameterError{Name: name}
		}
		warnings = append(warnings, interaction.ParameterWarning{Name: name, Code: "parameter_dropped"})
	}
	return output, warnings, nil
}

type fieldSupport struct {
	stop           bool
	responseFormat bool
}

func nameSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

// Default parameter vocabularies are read-only shared tables; configured
// overrides are copied into a per-request map by ApplyRequest.
var (
	openAIParameterSupport = nameSet(
		"seed", "frequency_penalty", "presence_penalty", "logprobs", "top_logprobs",
		"n", "user", "logit_bias", "reasoning_effort", "parallel_tool_calls",
		"store", "metadata", "service_tier", "stream_options",
		"max_completion_tokens", "modalities", "prediction", "web_search_options",
	)
	anthropicParameterSupport = nameSet(
		"top_k", "thinking", "metadata", "service_tier", "context_management",
		"mcp_servers", "container",
	)
	emptyParameterSet = map[string]bool{}
)

// defaultParameterSupport is the known extra-parameter vocabulary per
// provider type. Configured supported/passthrough lists are merged on top.
func defaultParameterSupport(providerType string) interaction.ParameterSupport {
	var supported map[string]bool
	switch strings.ToLower(strings.TrimSpace(providerType)) {
	case "openai", "openai-compatible", "azure-openai":
		supported = openAIParameterSupport
	case "anthropic", "bedrock", "vertex":
		supported = anthropicParameterSupport
	default:
		supported = emptyParameterSet
	}
	return interaction.ParameterSupport{Supported: supported, PassthroughAllowlist: emptyParameterSet}
}

func extendParameterSupport(base interaction.ParameterSupport, supportedNames, passthroughNames []string) interaction.ParameterSupport {
	if len(supportedNames) == 0 && len(passthroughNames) == 0 {
		return base
	}
	supported := make(map[string]bool, len(base.Supported)+len(supportedNames))
	for name := range base.Supported {
		supported[name] = true
	}
	for _, name := range supportedNames {
		supported[name] = true
	}
	passthrough := make(map[string]bool, len(passthroughNames))
	for _, name := range passthroughNames {
		passthrough[name] = true
	}
	return interaction.ParameterSupport{Supported: supported, PassthroughAllowlist: passthrough}
}

func defaultFieldSupport(providerType string) fieldSupport {
	switch strings.ToLower(strings.TrimSpace(providerType)) {
	case "anthropic", "bedrock", "vertex":
		return fieldSupport{stop: true, responseFormat: false}
	case "gemini":
		return fieldSupport{stop: false, responseFormat: false}
	default:
		return fieldSupport{stop: true, responseFormat: true}
	}
}

// ApplyRequest enforces the provider's parameter/field compatibility mode.
// Empty mode preserves legacy pass-through behavior. Strict rejects the first
// unsupported parameter/field; permissive drops it and returns a warning.
func ApplyRequest(request *interaction.UnifiedRequest, providerType string, configuredSupported, configuredPassthrough []string, mode interaction.ParameterMode) (*interaction.UnifiedRequest, []interaction.ParameterWarning, error) {
	if request == nil || mode == "" {
		return request, nil, nil
	}
	support := extendParameterSupport(defaultParameterSupport(providerType), configuredSupported, configuredPassthrough)
	filtered, warnings, err := Filter(request.Parameters, support, mode)
	if err != nil {
		return nil, nil, err
	}
	fields := defaultFieldSupport(providerType)
	var chatCopy interaction.ChatPayload
	chatChanged := false
	if request.Chat != nil {
		chatCopy = *request.Chat
		if len(chatCopy.ResponseFormat) > 0 && !fields.responseFormat {
			if mode == interaction.ParametersStrict {
				return nil, nil, &UnsupportedParameterError{Name: "response_format"}
			}
			chatCopy.ResponseFormat = nil
			chatChanged = true
			warnings = append(warnings, interaction.ParameterWarning{Name: "response_format", Code: "field_dropped"})
		}
		if len(chatCopy.Stop) > 0 && !fields.stop {
			if mode == interaction.ParametersStrict {
				return nil, nil, &UnsupportedParameterError{Name: "stop"}
			}
			chatCopy.Stop = nil
			chatChanged = true
			warnings = append(warnings, interaction.ParameterWarning{Name: "stop", Code: "field_dropped"})
		}
	}
	if len(warnings) == 0 {
		return request, nil, nil
	}
	copied := *request
	if chatChanged {
		copied.Chat = &chatCopy
	}
	if len(filtered) == 0 {
		copied.Parameters = nil
	} else {
		copied.Parameters = filtered
	}
	return &copied, warnings, nil
}
