package stream

import (
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestContentOfProtocols(t *testing.T) {
	for _, c := range []struct {
		name  string
		proto provider.Protocol
		body  string
		want  int
	}{
		{"chat text", provider.Chat, `{"choices":[{"delta":{"content":"hello"}}]}`, 5},
		{"chat reasoning", provider.Chat, `{"choices":[{"delta":{"reasoning_content":"hm"}}]}`, 2},
		{"chat tool", provider.Chat, `{"choices":[{"delta":{"tool_calls":[{"function":{"name":"read","arguments":"{}"}}]}}]}`, 6},
		{"responses delta", provider.Responses, `{"type":"response.output_text.delta","delta":"abc"}`, 3},
		{"responses done", provider.Responses, `{"type":"response.output_text.done","text":"abc"}`, 0},
		{"responses call", provider.Responses, `{"type":"response.output_item.added","item":{"type":"function_call","name":"shell"}}`, 5},
		{"anthropic text", provider.Anthropic, `{"type":"content_block_delta","delta":{"text":"abc"}}`, 3},
		{"anthropic thinking", provider.Anthropic, `{"type":"content_block_delta","delta":{"thinking":"de"}}`, 2},
		{"anthropic tool", provider.Anthropic, `{"type":"content_block_start","content_block":{"type":"tool_use","name":"grep"}}`, 4},
		{"gemini text", provider.Gemini, `{"candidates":[{"content":{"parts":[{"text":"abc"}]}}]}`, 3},
		{"gemini call", provider.Gemini, `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"ls","args":{}}}]}}]}`, 4},
	} {
		if got := ContentOf(c.proto, []byte(c.body)); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestContentCounterSplitAndWholeJSON(t *testing.T) {
	sse := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n: keepalive\ndata: {\"choices\":[{\"delta\":{\"content\":\"!\"}}]}\n\n"
	for _, size := range []int{1, 3, 11, len(sse)} {
		c := NewContentCounter(provider.Chat)
		for i := 0; i < len(sse); i += size {
			c.Add([]byte(sse[i:min(i+size, len(sse))]))
		}
		c.Flush()
		if !c.IsSSE() || c.Total() != 3 {
			t.Fatalf("size=%d: sse=%v total=%d, want true, 3", size, c.IsSSE(), c.Total())
		}
	}

	whole := NewContentCounter(provider.Chat)
	whole.Add([]byte(`  {"choices":[{"message":{"content":"whole"}}]}`))
	if whole.IsSSE() || len(whole.part) != 0 || len(whole.data) != 0 {
		t.Fatalf("whole JSON was read as stream or buffered: %+v", whole)
	}
	whole.Flush()
	if whole.Total() != 0 {
		t.Fatalf("whole JSON: total=%d, want 0", whole.Total())
	}

	// Oversized line is passed over, not held.
	huge := NewContentCounter(provider.Chat)
	huge.Add([]byte("data: \""))
	chunk := []byte(strings.Repeat("x", 64<<10))
	for i := 0; i < 2*LiveLineMost/len(chunk); i++ {
		huge.Add(chunk)
	}
	if len(huge.part) > LiveLineMost {
		t.Fatalf("held %d bytes of one line", len(huge.part))
	}
	huge.Add([]byte("\"\n\n"))
	huge.Add([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
	huge.Flush()
	if huge.Total() != 2 {
		t.Fatalf("after oversized line: total=%d, want 2", huge.Total())
	}
}
