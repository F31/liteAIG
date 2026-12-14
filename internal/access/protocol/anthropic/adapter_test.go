package anthropic

import (
	"bytes"
	"os"
	"testing"
)

func TestMessagesFixtureRoundTrip(t *testing.T) {
	data, err := os.ReadFile("testdata/messages.json")
	if err != nil {
		t.Fatal(err)
	}
	request, err := DecodeMessages(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Chat.Messages) != 2 || request.Chat.Messages[0].Role != "system" || string(request.Parameters["top_k"]) != "4" {
		t.Fatalf("request=%+v", request)
	}
	encoded, err := EncodeMessages(request)
	if err != nil || !bytes.Contains(encoded, []byte(`"system":"be concise"`)) {
		t.Fatalf("EncodeMessages()=%s,%v", encoded, err)
	}
}
func TestNormalizeStream(t *testing.T) {
	event, err := NormalizeStream([]byte(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`))
	if err != nil || event.Delta != "hi" {
		t.Fatalf("NormalizeStream()=%+v,%v", event, err)
	}
}

func TestNormalizeStreamReadsMessageStartUsage(t *testing.T) {
	start, err := NormalizeStream([]byte(`{"type":"message_start","message":{"id":"msg_1","model":"claude-3-5","usage":{"input_tokens":10,"output_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":5}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if start.Usage == nil || start.Usage.InputTokens != 10 || start.Usage.OutputTokens != 1 || start.Usage.CacheReadTokens != 5 || start.Usage.CacheWriteTokens != 2 {
		t.Fatalf("message_start usage = %+v", start.Usage)
	}
	if start.ID != "msg_1" || start.Model != "claude-3-5" {
		t.Fatalf("message_start metadata = %+v", start)
	}
	delta, err := NormalizeStream([]byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":20}}`))
	if err != nil {
		t.Fatal(err)
	}
	if delta.Usage == nil || delta.Usage.OutputTokens != 20 || !delta.Final {
		t.Fatalf("message_delta = %+v usage=%+v", delta, delta.Usage)
	}
}
