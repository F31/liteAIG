package params

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/F31/liteAIG/internal/kernel/interaction"
)

func TestFilterStrictAndPermissive(t *testing.T) {
	input := map[string]json.RawMessage{"seed": json.RawMessage("42"), "unsafe": json.RawMessage("true")}
	support := interaction.ParameterSupport{Supported: map[string]bool{"seed": true}}
	if _, _, err := Filter(input, support, interaction.ParametersStrict); err == nil {
		t.Fatal("strict mode accepted unsupported parameter")
	} else {
		var unsupported *UnsupportedParameterError
		if !errors.As(err, &unsupported) || unsupported.Name != "unsafe" {
			t.Fatalf("error=%v", err)
		}
	}
	output, warnings, err := Filter(input, support, interaction.ParametersPermissive)
	if err != nil || len(output) != 1 || len(warnings) != 1 {
		t.Fatalf("Filter()=%+v,%+v,%v", output, warnings, err)
	}
}

func TestApplyRequestCrossProviderFieldConformance(t *testing.T) {
	request := &interaction.UnifiedRequest{
		Model: "m",
		Chat: &interaction.ChatPayload{
			Messages:       []interaction.Message{{Role: "user", Content: "hi"}},
			Stop:           []string{"END"},
			ResponseFormat: json.RawMessage(`{"type":"json_object"}`),
		},
		Parameters: map[string]json.RawMessage{
			"seed":  json.RawMessage("42"),
			"top_k": json.RawMessage("5"),
		},
	}
	// OpenAI client -> Anthropic provider: seed and response_format are not
	// translated by the Anthropic encoder; top_k is valid and kept.
	filtered, warnings, err := ApplyRequest(request, "anthropic", nil, nil, interaction.ParametersPermissive)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := filtered.Parameters["seed"]; ok {
		t.Fatalf("seed leaked to Anthropic: %+v", filtered.Parameters)
	}
	if string(filtered.Parameters["top_k"]) != "5" {
		t.Fatalf("valid Anthropic parameter dropped: %+v", filtered.Parameters)
	}
	if len(filtered.Chat.Stop) != 1 {
		t.Fatalf("Anthropic stop_sequences dropped: %+v", filtered.Chat.Stop)
	}
	if len(filtered.Chat.ResponseFormat) != 0 {
		t.Fatalf("Anthropic response_format not dropped: %s", filtered.Chat.ResponseFormat)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %+v", warnings)
	}
	if _, warnings, err := ApplyRequest(request, "anthropic", nil, nil, interaction.ParametersStrict); err == nil || len(warnings) != 0 {
		t.Fatalf("strict Anthropic accepted incompatible fields: err=%v warnings=%+v", err, warnings)
	}
	// Anthropic client -> OpenAI provider: top_k is unsupported and rejected.
	openAIRequest := &interaction.UnifiedRequest{Model: "m", Chat: &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: "hi"}}}, Parameters: map[string]json.RawMessage{"top_k": json.RawMessage("5")}}
	if _, _, err := ApplyRequest(openAIRequest, "openai", nil, nil, interaction.ParametersStrict); err == nil {
		t.Fatal("strict OpenAI accepted top_k")
	}
	// Configured passthrough/supported parameters extend the defaults.
	custom := &interaction.UnifiedRequest{Model: "m", Parameters: map[string]json.RawMessage{"vendor_flag": json.RawMessage("true")}}
	filtered, warnings, err = ApplyRequest(custom, "gemini", nil, []string{"vendor_flag"}, interaction.ParametersStrict)
	if err != nil || len(filtered.Parameters) != 1 || len(warnings) != 0 {
		t.Fatalf("configured passthrough = %+v,%+v,%v", filtered, warnings, err)
	}
	// Empty mode preserves legacy pass-through.
	if same, _, err := ApplyRequest(request, "anthropic", nil, nil, ""); err != nil || same != request {
		t.Fatalf("empty mode changed request: %v %v", same, err)
	}
}

func TestConfiguredSupportDoesNotMutateDefaults(t *testing.T) {
	custom := &interaction.UnifiedRequest{Model: "m", Parameters: map[string]json.RawMessage{"vendor_flag": json.RawMessage("true")}}
	if _, _, err := ApplyRequest(custom, "openai", []string{"vendor_flag"}, nil, interaction.ParametersStrict); err != nil {
		t.Fatalf("configured supported parameter rejected: %v", err)
	}
	if _, _, err := ApplyRequest(custom, "openai", nil, nil, interaction.ParametersStrict); err == nil {
		t.Fatal("configured support leaked into shared defaults")
	}
}

func TestFilterAllowsExplicitPassthrough(t *testing.T) {
	input := map[string]json.RawMessage{"vendor_option": json.RawMessage(`"enabled"`)}
	support := interaction.ParameterSupport{PassthroughAllowlist: map[string]bool{"vendor_option": true}}
	output, warnings, err := Filter(input, support, interaction.ParametersStrict)
	if err != nil || len(warnings) != 0 || string(output["vendor_option"]) != `"enabled"` {
		t.Fatalf("Filter()=%+v,%+v,%v", output, warnings, err)
	}
}
