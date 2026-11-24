package protocol

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

type spyEncoder struct {
	events   []Event
	finished bool
}

func (s *spyEncoder) Event(ev Event) { s.events = append(s.events, ev) }
func (s *spyEncoder) Finish()        { s.finished = true }
func (s *spyEncoder) Keepalive()     {}

func TestAnthropicIDRoundTrip(t *testing.T) {
	if got := AnthropicOutID("toolu_safe-1"); got != "toolu_safe-1" {
		t.Fatalf("already-safe id changed: %q", got)
	}
	raw := "Bash:0#a65b"
	enc := AnthropicOutID(raw)
	if !strings.HasPrefix(enc, AnthropicIDMark) || !SafeIDChars.MatchString(enc) {
		t.Fatalf("unexpected encoded id %q", enc)
	}
	if dec := AnthropicInID(enc); dec != raw {
		t.Fatalf("AnthropicInID(%q) = %q, want %q", enc, dec, raw)
	}
	salted := SaltCallID("fc_1", "s1")
	if got := AnthropicInID(salted); got != salted {
		t.Fatalf("salted id should pass through unchanged, got %q", got)
	}
}

func TestFenceEncoderAndUnfence(t *testing.T) {
	got, ok := Unfence("```json\n{\"ok\":true}\n```")
	if !ok || got != `{"ok":true}` {
		t.Fatalf("Unfence = %q, %v", got, ok)
	}
	spy := &spyEncoder{}
	enc := &FenceEncoder{StreamEncoder: spy}
	enc.Event(Event{Kind: KText, Text: "```json\n"})
	enc.Event(Event{Kind: KText, Text: `{"a":1}`})
	enc.Event(Event{Kind: KText, Text: "\n```"})
	enc.Event(Event{Kind: KStop, Stop: "stop"})
	enc.Finish()
	if !spy.finished {
		t.Fatal("Finish not forwarded")
	}
	var text strings.Builder
	for _, ev := range spy.events {
		if ev.Kind == KText {
			text.WriteString(ev.Text)
		}
	}
	if text.String() != `{"a":1}` {
		t.Fatalf("FenceEncoder text = %q, want %q", text.String(), `{"a":1}`)
	}
}

func TestAddSystemAllProtocols(t *testing.T) {
	cases := []struct {
		proto provider.Protocol
		body  string
		path  string
	}{
		{provider.Anthropic, `{"system":"base","messages":[]}`, "system"},
		{provider.Chat, `{"messages":[{"role":"system","content":"base"},{"role":"user","content":"hi"}]}`, "messages.0.content"},
		{provider.Responses, `{"input":[{"type":"message","role":"user","content":"hi"}]}`, "input.0.content.0.text"},
		{provider.Gemini, `{"systemInstruction":{"parts":[{"text":"base"}]},"contents":[]}`, "systemInstruction.parts.1.text"},
	}
	for _, tc := range cases {
		out := AddSystem(tc.proto, []byte(tc.body), "extra-rule")
		if got := gjson.GetBytes(out, tc.path).String(); !strings.Contains(got, "extra-rule") {
			t.Errorf("proto %v: path %s = %q, full=%s", tc.proto, tc.path, got, out)
		}
	}
}

func TestEffortUpdatesRoundTrip(t *testing.T) {
	t.Cleanup(ResetEffortThreads)
	ResetEffortThreads()
	t1 := []byte(`{"model":"gpt-6-luna","reasoning":{"effort":"high"},"input":[{"role":"user","content":"a"}]}`)
	if _, ok := WithEffortUpdates("c1", "who", "gpt-6-luna", "high", t1); ok {
		t.Fatal("first turn should not inject update")
	}
	t2 := []byte(`{"model":"gpt-6-luna","reasoning":{"effort":"low"},"input":[{"role":"user","content":"a"},{"role":"assistant","content":"ok"},{"role":"user","content":"b"}]}`)
	out, ok := WithEffortUpdates("c1", "who", "gpt-6-luna", "low", t2)
	if !ok {
		t.Fatal("lowered effort on turn 2 should inject configuration_update")
	}
	if got := EffortUpdated(out); got != "low" {
		t.Fatalf("EffortUpdated = %q, want low", got)
	}
	rewritten := WithEffortUpdated(out, "medium")
	if got := EffortUpdated(rewritten); got != "medium" {
		t.Fatalf("WithEffortUpdated -> EffortUpdated = %q, want medium", got)
	}
}

func TestGeminiFreeObjectsAndCRDropper(t *testing.T) {
	body := []byte(`{"model":"google/gemini-3.8-flash","tools":[{"type":"function","function":{"name":"bridge","parameters":{"type":"object","properties":{"args":{"type":"object"}}}}}]}`)
	shaped := GeminiToolTypes(body)
	if got := gjson.GetBytes(shaped, "tools.0.function.parameters.properties.args.type").String(); got != "string" {
		t.Fatalf("expected free object rewritten to string: %s", shaped)
	}
	paths := FreeObjectPathsOf(body)
	if got := FreeArgs(`{"args":"{\"k\":1}"}`, paths["bridge"]); got != `{"args":{"k":1}}` {
		t.Fatalf("FreeArgs = %s", got)
	}

	var d CRDropper
	if got := d.Write(`{"a":"x\`) + d.Write(`ry\r\nz"}`) + d.Flush(); got != `{"a":"xy\r\nz"}` {
		t.Fatalf("CRDropper = %q", got)
	}
	if got := DropRawCR("a\rb\r\nc\r"); got != "ab\r\nc" {
		t.Fatalf("DropRawCR = %q", got)
	}
}

func TestTextCallsExtraction(t *testing.T) {
	names := map[string]bool{"read_file": true}
	calls, rest, ok := ParseTextCalls(`<tool_call>{"name":"read_file","arguments":{"path":"a.go"}}</tool_call>`, names)
	if !ok || len(calls) != 1 || calls[0].Name != "read_file" || rest != "" {
		t.Fatalf("ParseTextCalls = %+v %q %v", calls, rest, ok)
	}
	var got []Event
	see := &TextCallSee{Names: names, See: func(ev Event) { got = append(got, ev) }}
	see.Event(Event{Kind: KText, Text: `Checking <tool_call>{"name":"read_file","arguments":{"path":"a.go"}}</tool_call>`})
	see.Event(Event{Kind: KStop, Stop: "stop"})
	see.Release()
	var sawCall, sawStopTool bool
	for _, ev := range got {
		if ev.Kind == KToolStart && ev.Name == "read_file" {
			sawCall = true
		}
		if ev.Kind == KStop && ev.Stop == "tool" {
			sawStopTool = true
		}
	}
	if !sawCall || !sawStopTool {
		t.Fatalf("expected converted tool call and stop=tool, got %+v", got)
	}

	msg := map[string]json.RawMessage{
		"content": json.RawMessage(`"<tool_call>{\"name\":\"read_file\",\"arguments\":{\"path\":\"a.go\"}}</tool_call>"`),
	}
	if wrote, called := WholeTextCalls(msg, names); !wrote || !called {
		t.Fatalf("WholeTextCalls = %v, %v", wrote, called)
	}
}
