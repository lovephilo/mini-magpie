package gateway

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// grokReasonedCall is a real Grok reply (Grok Build 1.0.67's session title
// request, grok-4.6-build): a sealed reasoning item, a message, and a
// function call that ends before the message does.
const grokReasonedCallFile = "testdata/grok_reasoning_then_call.sse"

const grokReasonedCallID = "call-b35b8754-d11f-46c5-9c64-fed82640a7f7-0"

// askedCallID is the id of the one call a client of from was given in
// body, streamed or whole.
func askedCallID(t *testing.T, from provider.Protocol, body []byte, stream bool) string {
	t.Helper()
	var ids []string
	switch {
	case from == provider.Anthropic && stream:
		for _, ev := range sseData(t, body) {
			if cb, ok := ev["content_block"].(map[string]any); ok && cb["type"] == "tool_use" {
				ids = append(ids, cb["id"].(string))
			}
		}
	case from == provider.Anthropic:
		var m struct {
			Content []struct{ Type, ID string }
		}
		json.Unmarshal(body, &m)
		for _, c := range m.Content {
			if c.Type == "tool_use" {
				ids = append(ids, c.ID)
			}
		}
	case stream:
		for _, ev := range sseData(t, body) {
			for _, c := range ev["choices"].([]any) {
				d, _ := c.(map[string]any)["delta"].(map[string]any)
				tcs, _ := d["tool_calls"].([]any)
				for _, tc := range tcs {
					if id, _ := tc.(map[string]any)["id"].(string); id != "" {
						ids = append(ids, id)
					}
				}
			}
		}
	default:
		var m struct {
			Choices []struct {
				Message struct {
					ToolCalls []struct{ ID string } `json:"tool_calls"`
				}
			}
		}
		json.Unmarshal(body, &m)
		for _, c := range m.Choices {
			for _, tc := range c.Message.ToolCalls {
				ids = append(ids, tc.ID)
			}
		}
	}
	if len(ids) != 1 {
		t.Fatalf("%s client was given calls %v: %s", from, ids, body)
	}
	return ids[0]
}

// A Responses client receives call IDs in the upstream's own form.
func TestResponsesClientKeepsCallIDs(t *testing.T) {
	reply, err := os.ReadFile(grokReasonedCallFile)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	dec := carryReasoning(decoder(provider.Responses), provider.Responses, provider.Responses)
	for _, l := range strings.Split(string(reply), "\n") {
		if d, ok := strings.CutPrefix(l, "data: "); ok {
			dec(d, func(ev Event) {
				if ev.Kind == KToolStart {
					ids = append(ids, ev.ID)
				}
			})
		}
	}
	if len(ids) != 1 || ids[0] != grokReasonedCallID {
		t.Fatalf("a Responses client was given %v", ids)
	}
}

// An id whose kept reasoning magpie no longer has goes back as the call's
// own, with no reasoning; one a client cut short, or any other id, goes as
// it came.
func TestReasonedIDWithoutItsReasoning(t *testing.T) {
	fresh(t)
	id := reasonedID("call_1", []json.RawMessage{json.RawMessage(`{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"e"}`)})
	if own, items := unreasonedID(id); own != "call_1" || len(items) != 1 {
		t.Fatalf("%q: %q %v", id, own, items)
	}
	if own, items := unreasonedID(id[:len(id)-1]); own != id[:len(id)-1] || items != nil {
		t.Fatalf("cut short: %q %v", own, items)
	}
	os.RemoveAll(sigDir())
	if own, items := unreasonedID(id); own != "call_1" || items != nil {
		t.Fatalf("forgotten: %q %v", own, items)
	}
	for _, plain := range []string{"toolu_01", grokReasonedCallID, "call__rk16__"} {
		if own, items := unreasonedID(plain); own != plain || items != nil {
			t.Fatalf("%q came back %q %v", plain, own, items)
		}
	}
	r := &Request{Messages: []Message{
		{Role: "assistant", Parts: []Part{{Kind: Text, Text: "hi"}, {Kind: ToolCall, ID: id, Name: "f"}}},
		{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: id, Text: "ok"}}},
	}}
	unreasonCalls(r)
	if p := r.Messages[0].Parts; len(p) != 2 || p[1].ID != "call_1" || r.Messages[1].Parts[0].CallID != "call_1" {
		t.Fatalf("forgotten reasoning: %+v", r.Messages)
	}
}
