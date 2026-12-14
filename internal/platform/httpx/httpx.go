// Package httpx holds shared outbound HTTP/SSE resilience helpers.
package httpx

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
)

// MaxSSELineBytes bounds one SSE line. Provider streams can carry large JSON
// deltas (long tool-call arguments, base64 payloads); bufio.Scanner's 64 KiB
// default would cut healthy streams with ErrTooLong.
const MaxSSELineBytes = 8 << 20

const initialSSEBufferBytes = 64 << 10

// NewSSEScanner returns a line scanner with a provider-sized line budget.
func NewSSEScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, initialSSEBufferBytes), MaxSSELineBytes)
	return scanner
}

// IsRetryableTransportError reports whether an upstream transport failure is
// transient enough to retry or fail over: deadlines, premature EOFs, resets
// and other timeout/connection errors. A caller cancellation is never retryable.
func IsRetryableTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ETIMEDOUT) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// IsRetryableStatus reports whether an upstream HTTP status is transient
// enough to retry or fail over: timeouts, rate limits and 5xx responses.
func IsRetryableStatus(status int) bool {
	return status == 408 || status == 429 || status >= 500
}

// UpstreamStatus is the classified failure of one upstream HTTP response.
type UpstreamStatus struct {
	StatusCode        int
	ProviderCode      string
	Retryable         bool
	Failover          bool
	Unavailable       bool
	UnavailableReason string
}

// ClassifyResponse drains a bounded error body and classifies the response.
// Provider bodies may contain credentials, so only a sanitized provider code
// and classification reason leave this function.
func ClassifyResponse(response *http.Response) UpstreamStatus {
	if response == nil {
		return UpstreamStatus{}
	}
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	return ClassifyStatus(response.StatusCode, body)
}

// ClassifyStatus classifies an upstream HTTP error. A model/deployment
// "no channel" or not-found style rejection is a deployment-scoped failure:
// it is not retried on the same deployment, but it does allow failover and
// feeds the temporary deployment-unavailable memory.
func ClassifyStatus(statusCode int, body []byte) UpstreamStatus {
	code, message := providerErrorParts(body)
	lowerCode := strings.ToLower(code)
	combined := lowerCode + " " + strings.ToLower(message)
	reason := ""
	switch {
	case strings.Contains(combined, "no channel"),
		strings.Contains(combined, "no available channel"),
		strings.Contains(combined, "channel not found"),
		strings.Contains(combined, "no channels"),
		strings.Contains(combined, "无可用渠道"):
		reason = "no_channel"
	case statusCode == 404,
		strings.Contains(lowerCode, "model_not_found"),
		strings.Contains(lowerCode, "not_found_error"),
		strings.Contains(lowerCode, "resource_not_found"),
		strings.Contains(lowerCode, "modelnotfound"),
		strings.Contains(combined, "model not found"),
		strings.Contains(combined, "does not exist"),
		strings.Contains(combined, "unsupported model"):
		reason = "model_not_found"
	case strings.Contains(combined, "unsupported endpoint"),
		strings.Contains(combined, "endpoint not supported"):
		reason = "unsupported_endpoint"
	}
	retryable := IsRetryableStatus(statusCode)
	if reason != "" {
		retryable = false
	}
	return UpstreamStatus{
		StatusCode: statusCode, ProviderCode: code,
		Retryable: retryable, Failover: reason != "",
		Unavailable: reason != "", UnavailableReason: reason,
	}
}

func providerErrorParts(body []byte) (code, message string) {
	if len(body) == 0 {
		return "", ""
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return "", ""
	}
	object := root
	if nested, ok := root["error"].(map[string]any); ok {
		object = nested
	}
	for _, key := range []string{"code", "type", "status", "name"} {
		if value, ok := object[key].(string); ok && value != "" {
			code = sanitizeProviderCode(value)
			break
		}
	}
	if code == "" {
		for _, key := range []string{"type", "status", "code", "name"} {
			if value, ok := root[key].(string); ok && value != "" {
				code = sanitizeProviderCode(value)
				break
			}
		}
	}
	if value, ok := object["message"].(string); ok {
		message = value
	}
	if message == "" {
		if value, ok := root["message"].(string); ok {
			message = value
		}
	}
	return code, message
}

func sanitizeProviderCode(value string) string {
	var out strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			out.WriteRune(r)
		}
		if out.Len() >= 64 {
			break
		}
	}
	return out.String()
}
