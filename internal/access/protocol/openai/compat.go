package openai

import (
	"bytes"
	"io"
	"net/http"
	"strings"
)

const streamOptionsErrorBodyLimit = 4096

// RejectsStreamOptions reports whether an OpenAI-compatible relay rejected the
// gateway's automatic stream_options.include_usage field. The body is consumed;
// unrelated error bodies are restored so normal status classification still
// sees the provider payload.
func RejectsStreamOptions(response *http.Response) bool {
	if response == nil || (response.StatusCode != http.StatusBadRequest && response.StatusCode != http.StatusUnprocessableEntity) {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, streamOptionsErrorBodyLimit))
	_ = response.Body.Close()
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(body))
	retry := strings.Contains(lower, "stream_options") || strings.Contains(lower, "include_usage")
	if !retry {
		response.Body = io.NopCloser(bytes.NewReader(body))
	}
	return retry
}
