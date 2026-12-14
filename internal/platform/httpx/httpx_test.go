package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"
	"testing"
)

type timeoutError struct{}

func (timeoutError) Error() string   { return "timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestSSEScannerReadsLargeProviderLines(t *testing.T) {
	payload := "data: " + strings.Repeat("x", 2<<20) + "\n"
	scanner := NewSSEScanner(strings.NewReader(payload))
	if !scanner.Scan() {
		t.Fatalf("Scan() failed: %v", scanner.Err())
	}
	if len(scanner.Text()) != len("data: ")+2<<20 {
		t.Fatalf("line length = %d", len(scanner.Text()))
	}
}

func TestIsRetryableStatus(t *testing.T) {
	for _, status := range []int{408, 429, 500, 502, 503} {
		if !IsRetryableStatus(status) {
			t.Fatalf("status %d must be retryable", status)
		}
	}
	for _, status := range []int{200, 400, 401, 404} {
		if IsRetryableStatus(status) {
			t.Fatalf("status %d must not be retryable", status)
		}
	}
}

func TestClassifyStatusDeploymentScopedFailures(t *testing.T) {
	modelMissing := ClassifyStatus(404, []byte(`{"error":{"message":"The model does not exist","type":"invalid_request_error","code":"model_not_found"}}`))
	if !modelMissing.Unavailable || !modelMissing.Failover || modelMissing.Retryable || modelMissing.UnavailableReason != "model_not_found" || modelMissing.ProviderCode != "model_not_found" {
		t.Fatalf("model missing = %+v", modelMissing)
	}
	noChannel := ClassifyStatus(400, []byte(`{"error":{"message":"No available channel for model claude"}}`))
	if !noChannel.Unavailable || noChannel.UnavailableReason != "no_channel" || !noChannel.Failover {
		t.Fatalf("no channel = %+v", noChannel)
	}
	rateLimited := ClassifyStatus(429, []byte(`{"error":{"code":"rate_limit_exceeded"}}`))
	if !rateLimited.Retryable || rateLimited.Unavailable || rateLimited.Failover {
		t.Fatalf("rate limited = %+v", rateLimited)
	}
	badRequest := ClassifyStatus(400, []byte(`{"error":{"code":"bad_param"}}`))
	if badRequest.Retryable || badRequest.Failover || badRequest.Unavailable {
		t.Fatalf("bad request = %+v", badRequest)
	}
	secretBody := ClassifyStatus(404, []byte(`{"error":{"message":"provider-secret"}}`))
	if secretBody.ProviderCode == "provider-secret" || strings.Contains(secretBody.ProviderCode, " ") {
		t.Fatalf("provider code not sanitized: %+v", secretBody)
	}
}

func TestIsRetryableTransportError(t *testing.T) {
	retryable := []error{
		context.DeadlineExceeded,
		fmt.Errorf("read: %w", io.ErrUnexpectedEOF),
		io.EOF,
		fmt.Errorf("dial: %w", syscall.ECONNRESET),
		fmt.Errorf("dial: %w", syscall.ECONNREFUSED),
		timeoutError{},
	}
	for _, err := range retryable {
		if !IsRetryableTransportError(err) {
			t.Fatalf("%v must be retryable", err)
		}
	}
	nonRetryable := []error{
		nil,
		context.Canceled,
		errors.New("bad request"),
	}
	for _, err := range nonRetryable {
		if IsRetryableTransportError(err) {
			t.Fatalf("%v must not be retryable", err)
		}
	}
}
