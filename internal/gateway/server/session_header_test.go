package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/liteAIG/internal/kernel/interaction"
)

func TestApplySessionHeader(t *testing.T) {
	request := &interaction.UnifiedRequest{}
	httpRequest := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	httpRequest.Header.Set(sessionHeader, "  conversation-1  ")
	applySessionHeader(httpRequest, request)
	if request.SessionID != "conversation-1" {
		t.Fatalf("session = %q", request.SessionID)
	}
	// Existing decoded session (A2A) is never overwritten.
	existing := &interaction.UnifiedRequest{SessionID: "message-1"}
	applySessionHeader(httpRequest, existing)
	if existing.SessionID != "message-1" {
		t.Fatalf("existing session overwritten: %q", existing.SessionID)
	}
	// Oversized headers are ignored rather than stored in affinity state.
	oversized := &interaction.UnifiedRequest{}
	longRequest := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	longRequest.Header.Set(sessionHeader, strings.Repeat("x", maxSessionHeader+1))
	applySessionHeader(longRequest, oversized)
	if oversized.SessionID != "" {
		t.Fatalf("oversized session accepted: %q", oversized.SessionID)
	}
}
