package protocol

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestCompactingAndPrefill(t *testing.T) {
	req := &Request{
		System: "You are a context summarization assistant.",
		Messages: []Message{
			{Role: "user", Parts: []Part{{Kind: Text, Text: "hi"}}},
		},
	}
	if !Compacting(req) {
		t.Fatal("expected Compacting=true for Pi compaction system prompt")
	}
	if got := ModelLastAsk(req); got != CompactLastText {
		t.Fatalf("ModelLastAsk(compacting) = %q, want %q", got, CompactLastText)
	}
	if got := ModelLastAsk(&Request{}); got != ContinueText {
		t.Fatalf("ModelLastAsk(plain) = %q, want %q", got, ContinueText)
	}
	if !RefusesPrefill(400, []byte("This model does not support assistant message prefill.")) {
		t.Fatal("expected RefusesPrefill=true")
	}
	if RefusesPrefill(500, []byte("does not support assistant message prefill")) {
		t.Fatal("500 should not match RefusesPrefill")
	}
	out, ok := UserLastBody(true, []byte(`{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"draft"}]}`))
	if !ok || !bytes.Contains(out, []byte(ContinueText)) {
		t.Fatalf("UserLastBody(chat) = (%s, %v)", out, ok)
	}
}

func TestStrictInputKindsAndBillingLine(t *testing.T) {
	chat := []byte(`{"tools":[{"type":"function","function":{"name":"f","strict":false}}]}`)
	stripped, ok := WithoutToolStrict(provider.Chat, chat)
	if !ok || bytes.Contains(stripped, []byte(`"strict"`)) {
		t.Fatalf("WithoutToolStrict = (%s, %v)", stripped, ok)
	}

	if !HasOtherItem([]byte(`{"input":[{"type":"agent_message","content":"task"}]}`)) {
		t.Fatal("expected HasOtherItem=true for agent_message")
	}
	if HasOtherItem([]byte(`{"input":[{"type":"message","role":"user","content":"hi"}]}`)) {
		t.Fatal("expected HasOtherItem=false for plain message")
	}

	if !KeepsBillingLine(provider.Anthropic, "claude-opus-4", "") {
		t.Fatal("expected Claude on Anthropic to keep billing line")
	}
	if KeepsBillingLine(provider.Anthropic, "deepseek-v3", "") {
		t.Fatal("expected DeepSeek on Anthropic to drop billing line")
	}
	body := []byte(`{"system":[{"type":"text","text":"x-anthropic-billing-header: cc_version=1; cch=abc;"},{"type":"text","text":"hello"}],"messages":[]}`)
	cleaned := WithoutBillingLine(body)
	if bytes.Contains(cleaned, []byte("x-anthropic-billing-header")) || !bytes.Contains(cleaned, []byte("hello")) {
		t.Fatalf("WithoutBillingLine = %s", cleaned)
	}
}

func TestChatShapersAndAdditionalTools(t *testing.T) {
	shaped := ShapeChatTools([]byte(`{"tools":[{"name":"ls","inputSchema":{"type":"object"}}]}`))
	if !bytes.Contains(shaped, []byte(`"function"`)) || !bytes.Contains(shaped, []byte(`"parameters"`)) {
		t.Fatalf("ShapeChatTools = %s", shaped)
	}

	joined := TextPartsAsString([]byte(`{"messages":[{"role":"user","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}]}`))
	if !bytes.Contains(joined, []byte(`"content":"a\nb"`)) {
		t.Fatalf("TextPartsAsString = %s", joined)
	}

	lifted := LiftMessageTools([]byte(`{"messages":[{"role":"system","tools":[{"type":"function","function":{"name":"ping"}}]},{"role":"user","content":"hi"}]}`))
	if !bytes.Contains(lifted, []byte(`"tools"`)) || bytes.Contains(lifted, []byte(`"role":"system"`)) {
		t.Fatalf("LiftMessageTools = %s", lifted)
	}

	lite := []byte(`{"model":"gpt-5","reasoning":{"effort":"high","context":"all_turns"},"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":"1","k":"v"},"input":[{"type":"additional_tools","tools":[{"type":"namespace","name":"functions","tools":[{"type":"function","name":"shell"}]}]},{"type":"function_call","namespace":"functions","name":"shell","call_id":"c1","arguments":"{}"}]}`)
	plain := FromLite(lite)
	if bytes.Contains(plain, []byte("additional_tools")) || bytes.Contains(plain, []byte(`"context"`)) || bytes.Contains(plain, []byte("codex_responses_lite")) {
		t.Fatalf("FromLite left lite artifacts: %s", plain)
	}
	if !bytes.Contains(plain, []byte(`"tools":[`)) {
		t.Fatalf("FromLite did not lift tools: %s", plain)
	}
}

func TestCiterAndFirstRunes(t *testing.T) {
	if got := FirstRunes("你好世界", 2); got != "你好" {
		t.Fatalf("FirstRunes = %q, want 你好", got)
	}
	c := &Citer{Hits: []Hit{{Title: "Docs", URL: "https://example.com/a", Cited: strings.Repeat("x", 200)}}}
	if !c.On() {
		t.Fatal("expected Citer.On()=true")
	}
	var lines []string
	var cited int
	say := func(text string, cites []map[string]any, _ bool) {
		lines = append(lines, text)
		if len(cites) > 0 {
			cited += len(cites)
			if len(cites[0]["cited_text"].(string)) != CitedTextMost {
				t.Fatalf("cited_text len = %d, want %d", len(cites[0]["cited_text"].(string)), CitedTextMost)
			}
		}
	}
	c.Feed("See https://example.com/a.\n\nplain", say)
	c.Flush(say)
	if len(lines) != 2 || cited != 1 {
		t.Fatalf("got %d lines, %d cites: %#v", len(lines), cited, lines)
	}
}
