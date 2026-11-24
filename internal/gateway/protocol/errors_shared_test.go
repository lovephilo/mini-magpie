package protocol

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestErrorsAndUpstreamHelpers(t *testing.T) {
	if note, ok := PolicyRefusal([]byte(`{"error":{"code":"bio_policy","message":"blocked"}}`)); !ok || note == "" {
		t.Fatalf("PolicyRefusal(bio_policy) = (%q, %v)", note, ok)
	}
	code, status, said := FilterRefused(`{"type":"response.failed","response":{"error":{"code":"cyber_policy","message":"refused"}}}`)
	if code != "cyber_policy" || status != RefusedStatus || len(said) == 0 {
		t.Fatalf("FilterRefused = (%q, %d, %s)", code, status, said)
	}
	if !TooLong(400, "context_length_exceeded") {
		t.Fatal("expected TooLong=true for context_length_exceeded")
	}
	if TooLong(400, "prompt too long, rate limit exceeded") || TooLong(400, "max_tokens too large") {
		t.Fatal("rate limit and max_tokens errors should not be TooLong")
	}
	if got := NamedStatus([]byte(`{"error":{"status":503,"message":"unavailable"}}`)); got != 503 {
		t.Fatalf("NamedStatus = %d, want 503", got)
	}
	if got := TextStatus("upstream failed (HTTP 503)"); got != 503 {
		t.Fatalf("TextStatus = %d, want 503", got)
	}
	if got := TextStatus(EmptyReply + " (HTTP 502)"); got != 0 {
		t.Fatalf("TextStatus(MagpieSaid) = %d, want 0", got)
	}

	ev, ok := CarriedError(`{"type":"error","error":{"status":502,"message":"bad gateway"}}`)
	if !ok || ev.Kind != KError || ev.Status != 502 || ev.Text != "bad gateway" {
		t.Fatalf("CarriedError = (%+v, %v)", ev, ok)
	}
	if got := UpstreamOf([]byte(`{"provider":"openrouter"}`)); got != "openrouter" {
		t.Fatalf("UpstreamOf = %q", got)
	}
	if !ReplyEnds(provider.Anthropic, `{"type":"message_stop"}`, "") {
		t.Fatal("expected Anthropic message_stop to end reply")
	}
	if !GeminiEnds([]byte(`{"candidates":[{"finishReason":"STOP"}]}`)) {
		t.Fatal("expected Gemini finishReason to end reply")
	}
}

func TestCodecSharedHelpers(t *testing.T) {
	restore := SetPingEvery(25 * time.Millisecond)
	if PingEvery() != 25*time.Millisecond {
		t.Fatalf("PingEvery = %v, want 25ms", PingEvery())
	}
	restore()
	if PingEvery() != time.Minute {
		t.Fatalf("restored PingEvery = %v, want 1m", PingEvery())
	}

	if ChatPrefill("api.deepseek.com", "deepseek-chat") != "prefix" {
		t.Fatal("expected prefix for deepseek")
	}
	if ChatPrefill("api.moonshot.ai", "kimi-k2") != "partial" {
		t.Fatal("expected partial for moonshot/kimi")
	}
	if !SearchModel("gemini-2.5-pro") || SearchModel("claude-sonnet-4") {
		t.Fatal("unexpected SearchModel result")
	}
	tool := SearchTool([]Tool{{Name: "web_search"}})
	if tool.Name != "magpie_web_search" {
		t.Fatalf("SearchTool name = %q, want magpie_web_search", tool.Name)
	}
	refs := ToolRefs(json.RawMessage(`[{"type":"tool_reference","tool_name":"Read"},{"type":"tool_reference","tool_name":"Bash"}]`))
	if len(refs) != 2 || refs[0] != "Read" || refs[1] != "Bash" {
		t.Fatalf("ToolRefs = %v", refs)
	}
	if got := OutputConfigEffort([]byte(`{"output_config":{"effort":"high"}}`)); got != "high" {
		t.Fatalf("OutputConfigEffort = %q, want high", got)
	}
}
