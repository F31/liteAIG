package middleware

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/kernel/interaction"
)

type requestHookFunc func(context.Context, Meta, *interaction.UnifiedRequest) error

func (f requestHookFunc) OnRequest(ctx context.Context, meta Meta, request *interaction.UnifiedRequest) error {
	return f(ctx, meta, request)
}

type responseHookFunc func(context.Context, Meta, *interaction.UnifiedResponse) error

func (f responseHookFunc) OnResponse(ctx context.Context, meta Meta, response *interaction.UnifiedResponse) error {
	return f(ctx, meta, response)
}

func requestWithContent(content string) *interaction.UnifiedRequest {
	return &interaction.UnifiedRequest{
		Model: "default-chat",
		Chat:  &interaction.ChatPayload{Messages: []interaction.Message{{Role: "user", Content: content}}},
	}
}

func TestChainRunsHooksInOrderAndAppliesMutations(t *testing.T) {
	var order []string
	chain, err := NewChain([]Registration{
		{Name: "first", RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			order = append(order, "first")
			request.Chat.Messages[0].Content += "-one"
			return nil
		})},
		{Name: "second", RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			order = append(order, "second")
			request.Chat.Messages[0].Content += "-two"
			return nil
		})},
		{Name: "response", ResponseHook: responseHookFunc(func(_ context.Context, _ Meta, response *interaction.UnifiedResponse) error {
			order = append(order, "response")
			response.Choices[0].Message.Content += "-done"
			return nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := requestWithContent("hi")
	updated, err := chain.Request(context.Background(), Meta{RequestID: "r1"}, request)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Chat.Messages[0].Content != "hi-one-two" {
		t.Fatalf("request content = %q", updated.Chat.Messages[0].Content)
	}
	if request.Chat.Messages[0].Content != "hi" {
		t.Fatalf("original request mutated: %q", request.Chat.Messages[0].Content)
	}
	response := &interaction.UnifiedResponse{Choices: []interaction.Choice{{Message: interaction.Message{Role: "assistant", Content: "answer"}}}}
	updatedResponse, err := chain.Response(context.Background(), Meta{RequestID: "r1"}, response)
	if err != nil {
		t.Fatal(err)
	}
	if updatedResponse.Choices[0].Message.Content != "answer-done" {
		t.Fatalf("response content = %q", updatedResponse.Choices[0].Message.Content)
	}
	if strings.Join(order, ",") != "first,second,response" {
		t.Fatalf("hook order = %v", order)
	}
}

func TestFailOpenDiscardsFailedHookAndContinues(t *testing.T) {
	var failures []Failure
	chain, err := NewChain([]Registration{
		{Name: "bad", FailMode: FailOpen, RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			request.Chat.Messages[0].Content = "CORRUPTED"
			return errors.New("boom")
		})},
		{Name: "good", RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			request.Chat.Messages[0].Content += "-ok"
			return nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	chain.SetObserver(func(_ context.Context, failure Failure) { failures = append(failures, failure) })
	updated, err := chain.Request(context.Background(), Meta{RequestID: "r1", TenantID: "t", ProjectID: "p"}, requestWithContent("hi"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Chat.Messages[0].Content != "hi-ok" {
		t.Fatalf("failed hook mutation leaked: %q", updated.Chat.Messages[0].Content)
	}
	if len(failures) != 1 || failures[0].Hook != "bad" || failures[0].Reason != "error" || failures[0].Mode != FailOpen || failures[0].TenantID != "t" {
		t.Fatalf("failures = %+v", failures)
	}
}

func TestFailClosedRejectsAndReportsPanic(t *testing.T) {
	chain, err := NewChain([]Registration{
		{Name: "bad", RequestHook: requestHookFunc(func(context.Context, Meta, *interaction.UnifiedRequest) error {
			return errors.New("boom")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	var failures []Failure
	chain.SetObserver(func(_ context.Context, failure Failure) { failures = append(failures, failure) })
	_, err = chain.Request(context.Background(), Meta{RequestID: "r1"}, requestWithContent("hi"))
	if err == nil || !strings.Contains(err.Error(), "MIDDLEWARE_FAILED") {
		t.Fatalf("fail-closed error = %v", err)
	}
	if len(failures) != 1 || failures[0].Mode != FailClosed {
		t.Fatalf("failures = %+v", failures)
	}
	panicChain, err := NewChain([]Registration{
		{Name: "panics", FailMode: FailOpen, RequestHook: requestHookFunc(func(context.Context, Meta, *interaction.UnifiedRequest) error {
			panic("secret detail")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	var panicFailure []Failure
	panicChain.SetObserver(func(_ context.Context, failure Failure) { panicFailure = append(panicFailure, failure) })
	updated, err := panicChain.Request(context.Background(), Meta{RequestID: "r2"}, requestWithContent("hi"))
	if err != nil || updated.Chat.Messages[0].Content != "hi" {
		t.Fatalf("panic fail-open = %+v, %v", updated, err)
	}
	if len(panicFailure) != 1 || panicFailure[0].Reason != "panic" || strings.Contains(panicFailure[0].Reason, "secret") {
		t.Fatalf("panic failures = %+v", panicFailure)
	}
}

func TestHookTimeoutIsBounded(t *testing.T) {
	chain, err := NewChain([]Registration{
		{Name: "slow", Timeout: 10 * time.Millisecond, RequestHook: requestHookFunc(func(ctx context.Context, _ Meta, _ *interaction.UnifiedRequest) error {
			<-ctx.Done()
			return ctx.Err()
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	var failures []Failure
	chain.SetObserver(func(_ context.Context, failure Failure) { failures = append(failures, failure) })
	started := time.Now()
	_, err = chain.Request(context.Background(), Meta{RequestID: "r1"}, requestWithContent("hi"))
	if err == nil {
		t.Fatal("timed-out fail-closed hook must error")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("timeout not enforced: %v", elapsed)
	}
	if len(failures) != 1 || failures[0].Reason != "timeout" {
		t.Fatalf("failures = %+v", failures)
	}
}

func TestNewChainValidatesRegistrations(t *testing.T) {
	if chain, err := NewChain(nil); err != nil || chain != nil {
		t.Fatalf("empty chain = %v, %v", chain, err)
	}
	noop := requestHookFunc(func(context.Context, Meta, *interaction.UnifiedRequest) error { return nil })
	invalid := [][]Registration{
		{{Name: "", RequestHook: noop}},
		{{Name: "dup", RequestHook: noop}, {Name: "dup", RequestHook: noop}},
		{{Name: "empty"}},
		{{Name: "mode", FailMode: "sometimes", RequestHook: noop}},
		{{Name: "negative", Timeout: -time.Second, RequestHook: noop}},
	}
	for _, registrations := range invalid {
		if _, err := NewChain(registrations); err == nil {
			t.Fatalf("invalid registrations accepted: %+v", registrations)
		}
	}
}

func TestReadOnlyHookSkipsCloneAndMutatingHookIsolatesOriginal(t *testing.T) {
	original := requestWithContent("hi")
	var readOnlySawOriginal bool
	chain, err := NewChain([]Registration{
		{Name: "observer", ReadOnly: true, RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			readOnlySawOriginal = request == original
			return nil
		})},
		{Name: "rewrite", RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			request.Chat.Messages[0].Content += "-edited"
			return nil
		})},
		{Name: "observer-after", ReadOnly: true, RequestHook: requestHookFunc(func(_ context.Context, _ Meta, request *interaction.UnifiedRequest) error {
			if request.Chat.Messages[0].Content != "hi-edited" {
				t.Errorf("read-only hook saw stale payload: %q", request.Chat.Messages[0].Content)
			}
			return nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := original
	updated, err := chain.Request(context.Background(), Meta{RequestID: "r1"}, request)
	if err != nil {
		t.Fatal(err)
	}
	if !readOnlySawOriginal || updated.Chat.Messages[0].Content != "hi-edited" {
		t.Fatalf("updated = %+v, sawOriginal=%t", updated.Chat.Messages[0].Content, readOnlySawOriginal)
	}
	if request.Chat.Messages[0].Content != "hi" {
		t.Fatalf("original mutated: %q", request.Chat.Messages[0].Content)
	}
}
