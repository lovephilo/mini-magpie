package protocol

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestUsageJSONOmitsInternalFlags(t *testing.T) {
	u := Usage{
		Input:                  10,
		Output:                 20,
		CacheRead:              30,
		CacheWrite:             40,
		CacheWrite1h:           15,
		CacheCreationReported:  true,
		CacheCreationHasCounts: true,
		CacheUnknown:           true,
		Searches:               3,
		Restart:                true,
		Reasoning:              5,
	}
	b, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal usage: %v", err)
	}
	s := string(b)
	for _, forbidden := range []string{
		"CacheCreationReported",
		"CacheCreationHasCounts",
		"CacheUnknown",
		"Searches",
		"Restart",
	} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("usage JSON leaked internal field %q: %s", forbidden, s)
		}
	}
}

func TestUsageWireConversions(t *testing.T) {
	in := AnthropicUsage{
		InputTokens:              100,
		OutputTokens:             50,
		CacheReadInputTokens:     200,
		CacheCreationInputTokens: 30,
		CacheCreation:            &AnthropicCacheCreation{Ephemeral5m: 10, Ephemeral1h: 20},
		OutputTokensDetails:      &AnthropicOutputDetails{ThinkingTokens: 12},
	}
	u := in.Usage()
	if u.Input != 100 || u.Output != 50 || u.CacheRead != 200 || u.CacheWrite != 30 || u.CacheWrite1h != 20 || u.Reasoning != 12 {
		t.Fatalf("unexpected parsed usage: %+v", u)
	}
	if !u.CacheCreationReported || !u.CacheCreationHasCounts {
		t.Fatalf("expected cache creation flags set: %+v", u)
	}
	back := u.Anthropic()
	if back.CacheCreation == nil || back.CacheCreation.Ephemeral5m != 10 || back.CacheCreation.Ephemeral1h != 20 {
		t.Fatalf("unexpected Anthropic round-trip: %+v", back)
	}
	if got := u.Chat(); got["prompt_tokens"] != 330 || got["total_tokens"] != 380 {
		t.Fatalf("unexpected Chat usage: %+v", got)
	}
	if got := u.Responses(); got["input_tokens"] != 330 || got["output_tokens"] != 50 {
		t.Fatalf("unexpected Responses usage: %+v", got)
	}
	if got := u.Gemini(); got["promptTokenCount"] != 330 || got["candidatesTokenCount"] != 38 || got["thoughtsTokenCount"] != 12 {
		t.Fatalf("unexpected Gemini usage: %+v", got)
	}
}

func TestCollectorAndRequestHelpers(t *testing.T) {
	var c Collector
	c.Add(Event{Kind: KStart, MsgID: "m1", Model: "claude"})
	c.Add(Event{Kind: KThinkStart})
	c.Add(Event{Kind: KThink, Text: "plan"})
	c.Add(Event{Kind: KSig, Text: "sig1", Name: SealAnthropic})
	c.Add(Event{Kind: KText, Text: "hi "})
	c.Add(Event{Kind: KText, Text: "there"})
	c.Add(Event{Kind: KToolStart, ID: "call_1", Name: "lookup"})
	c.Add(Event{Kind: KToolArgs, Text: `{"q":"go"}`})
	res := c.Finish()
	if res.Stop != "tool" || len(res.Parts) != 3 {
		t.Fatalf("unexpected collected result: %+v", res)
	}
	if res.Parts[0].Kind != Thinking || res.Parts[0].SignedBy != SealAnthropic {
		t.Fatalf("unexpected thinking part: %+v", res.Parts[0])
	}
	if res.Parts[1].Text != "hi there" || string(res.Parts[2].Args) != `{"q":"go"}` {
		t.Fatalf("unexpected text/tool parts: %+v", res.Parts)
	}

	r := &Request{
		Messages: []Message{
			{Role: "user", Parts: []Part{{Kind: Text, Text: "hello"}}},
			{Role: "assistant", Parts: []Part{{Kind: Text, Text: "partial"}}},
		},
	}
	if !r.EndsWithAssistant() {
		t.Fatal("expected EndsWithAssistant true")
	}
	u := r.UserLast()
	if len(u.Messages) != 3 || u.Messages[2].Role != "user" || u.Messages[2].Parts[0].Text != ContinueText {
		t.Fatalf("unexpected UserLast: %+v", u.Messages)
	}
	if len(r.Messages) != 2 {
		t.Fatal("UserLast mutated original request")
	}
}

func TestHistoryToolsAndBillingHeader(t *testing.T) {
	body := []byte(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"old_tool","input":{}}]}]}`)
	out, added, toolless := WithHistoryTools(provider.Anthropic, body)
	if !toolless || len(added) != 1 || added[0] != "old_tool" {
		t.Fatalf("unexpected WithHistoryTools: added=%v toolless=%v", added, toolless)
	}
	if !strings.Contains(string(out), `"old_tool"`) || !strings.Contains(string(out), `"none"`) {
		t.Fatalf("unexpected stub body: %s", out)
	}
	if !RefusesHistoryTools([]byte(`tool "old_tool" not found`), added, toolless) {
		t.Fatal("expected RefusesHistoryTools true")
	}
	if got := WithoutBillingHeader("x-anthropic-billing-header: cc_version=1.0; cch=abc; hello"); got != "hello" {
		t.Fatalf("unexpected WithoutBillingHeader: %q", got)
	}
}
