package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	gatewaymiddleware "github.com/F31/liteAIG/internal/gateway/middleware"
	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

type requestHook func(context.Context, gatewaymiddleware.Meta, *interaction.UnifiedRequest) error

func (f requestHook) OnRequest(ctx context.Context, meta gatewaymiddleware.Meta, request *interaction.UnifiedRequest) error {
	return f(ctx, meta, request)
}

type responseHook func(context.Context, gatewaymiddleware.Meta, *interaction.UnifiedResponse) error

func (f responseHook) OnResponse(ctx context.Context, meta gatewaymiddleware.Meta, response *interaction.UnifiedResponse) error {
	return f(ctx, meta, response)
}

func TestPipelineMiddlewareHooksTransformRequestAndResponse(t *testing.T) {
	var seenMeta gatewaymiddleware.Meta
	chain, err := gatewaymiddleware.NewChain([]gatewaymiddleware.Registration{
		{Name: "rewrite", RequestHook: requestHook(func(_ context.Context, meta gatewaymiddleware.Meta, request *interaction.UnifiedRequest) error {
			seenMeta = meta
			request.Chat.Messages[0].Content += " [mw]"
			return nil
		})},
		{Name: "annotate", ResponseHook: responseHook(func(_ context.Context, _ gatewaymiddleware.Meta, response *interaction.UnifiedResponse) error {
			response.Choices[0].Message.Content += " [resp-mw]"
			return nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	pipeline := &litePipeline{middleware: chain}
	request := &kernel.RequestContext{
		RequestID:   "r1",
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project", SessionID: "session-1"},
		Request: &interaction.UnifiedRequest{
			Model: "default-chat",
			Chat:  &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: "hello"}}},
		},
		Response: &interaction.UnifiedResponse{Choices: []interaction.Choice{{Message: interaction.Message{Role: "assistant", Content: "hi"}}}},
	}
	if err := pipeline.runRequestMiddleware(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if request.Request.Chat.Messages[0].Content != "hello [mw]" {
		t.Fatalf("request content = %q", request.Request.Chat.Messages[0].Content)
	}
	if seenMeta.RequestID != "r1" || seenMeta.TenantID != "tenant" || seenMeta.ProjectID != "project" || seenMeta.SessionID != "session-1" || seenMeta.LogicalModel != "default-chat" {
		t.Fatalf("meta = %+v", seenMeta)
	}
	if err := pipeline.runResponseMiddleware(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if request.Response.Choices[0].Message.Content != "hi [resp-mw]" {
		t.Fatalf("response content = %q", request.Response.Choices[0].Message.Content)
	}
}

func TestPipelineMiddlewareFailClosedReturnsStableError(t *testing.T) {
	chain, err := gatewaymiddleware.NewChain([]gatewaymiddleware.Registration{
		{Name: "broken", RequestHook: requestHook(func(context.Context, gatewaymiddleware.Meta, *interaction.UnifiedRequest) error {
			return errors.New("internal detail")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	pipeline := &litePipeline{middleware: chain}
	request := &kernel.RequestContext{
		RequestID:   "r2",
		Interaction: &interaction.Context{TenantID: "tenant", ProjectID: "project"},
		Request: &interaction.UnifiedRequest{
			Model: "default-chat",
			Chat:  &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: "hello"}}},
		},
	}
	err = pipeline.runRequestMiddleware(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "MIDDLEWARE_FAILED") || strings.Contains(err.Error(), "internal detail") {
		t.Fatalf("fail-closed error = %v", err)
	}
}
