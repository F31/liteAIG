package openai

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRejectsStreamOptionsOnlyMatchesCompatErrors(t *testing.T) {
	rejected := &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"Unrecognized request argument supplied: stream_options"}}`))}
	if !RejectsStreamOptions(rejected) {
		t.Fatal("stream_options rejection not detected")
	}
	unrelatedBody := `{"error":{"message":"temperature out of range"}}`
	unrelated := &http.Response{StatusCode: http.StatusUnprocessableEntity, Body: io.NopCloser(strings.NewReader(unrelatedBody))}
	if RejectsStreamOptions(unrelated) {
		t.Fatal("unrelated error classified as stream_options rejection")
	}
	restored, err := io.ReadAll(unrelated.Body)
	if err != nil || string(restored) != unrelatedBody {
		t.Fatalf("unrelated body not restored: %q err=%v", restored, err)
	}
	otherStatus := &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("stream_options"))}
	if RejectsStreamOptions(otherStatus) {
		t.Fatal("non-400/422 error classified as stream_options rejection")
	}
}
