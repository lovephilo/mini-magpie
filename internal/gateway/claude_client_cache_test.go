package gateway

import (
	"strings"
	"testing"
)

func TestClaudeClientCacheValidation(t *testing.T) {
	mark := `"cache_control":{"type":"ephemeral"}`
	long := `"cache_control":{"type":"ephemeral","ttl":"1h"}`
	for _, tc := range []struct{ name, fields, messages, contains string }{
		{"five", `"system":[{"type":"text","text":"1",` + mark + `},{"type":"text","text":"2",` + mark + `},{"type":"text","text":"3",` + mark + `},{"type":"text","text":"4",` + mark + `}],`, `[{"role":"user","content":[{"type":"text","text":"5",` + mark + `}]}]`, "maximum of 4"},
		{"six_including_top", mark + `,"system":[{"type":"text","text":"1",` + mark + `},{"type":"text","text":"2",` + mark + `},{"type":"text","text":"3",` + mark + `},{"type":"text","text":"4",` + mark + `}],`, `[{"role":"user","content":[{"type":"text","text":"5",` + mark + `}]}]`, "A maximum of 4 blocks with cache_control may be provided. Found 6."},
		{"tool_system_order", `"tools":[{"name":"read","input_schema":{"type":"object"},` + mark + `}],"system":[{"type":"text","text":"system",` + long + `}],`, `[{"role":"user","content":"hi"}]`, "1h"},
		{"system_message_order", `"system":[{"type":"text","text":"system",` + mark + `}],`, `[{"role":"user","content":[{"type":"text","text":"hi",` + long + `}]}]`, "1h"},
		{"message_top_order", long + `,`, `[{"role":"user","content":[{"type":"text","text":"pin",` + mark + `},{"type":"text","text":"tail"}]}]`, "1h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"model":"claude-sonnet-5","max_tokens":10,` + tc.fields + `"messages":` + tc.messages + `}`
			if _, err := parseAnthropicRequest([]byte(body), true); err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("validation error = %v, want %q", err, tc.contains)
			}
		})
	}
}
