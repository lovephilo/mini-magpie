package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

type memUnfit map[string]bool

func (m memUnfit) key(providerID, key string, proto provider.Protocol) string {
	return providerID + "\x00" + string(proto) + "\x00" + key
}

func (m memUnfit) Fits(providerID, key string, proto provider.Protocol) bool {
	return !m[m.key(providerID, key, proto)]
}

func (m memUnfit) MarkUnfit(providerID, key string, proto provider.Protocol) {
	m[m.key(providerID, key, proto)] = true
}

func TestWave4AdaptiveShapesAndBetas(t *testing.T) {
	u := make(memUnfit)
	p := provider.Provider{ID: "relay"}

	body := []byte(`{"model":"claude-sonnet-4-6","thinking":{"type":"adaptive","display":"updates"},"safeguards":{"mode":"auto"},"messages":[{"role":"user","content":"hi"}]}`)
	errBody := []byte(`{"error":{"message":"thinking.adaptive.display: Input should be 'summarized', 'omitted'; safeguards: Extra inputs are not permitted"}}`)
	if !RefuseShapes(u, p, errBody, body) {
		t.Fatal("expected RefuseShapes to record display and safeguards refusals")
	}
	cleaned := string(WithoutRefusedShapes(u, p, body))
	if strings.Contains(cleaned, `"safeguards"`) || strings.Contains(cleaned, `"updates"`) {
		t.Fatalf("WithoutRefusedShapes did not strip refused fields: %s", cleaned)
	}

	h := http.Header{"Anthropic-Beta": {"oauth-2025-04-20, prompt-caching-2024-07-31, bad-beta-1"}}
	asked := AskedBetas(h)
	if strings.Join(asked, ",") != "prompt-caching-2024-07-31,bad-beta-1" {
		t.Fatalf("AskedBetas = %v", asked)
	}
	fresh := RefuseBetas(u, p, []byte(`unsupported beta header(s): bad-beta-1`))
	if len(fresh) != 1 || fresh[0] != "bad-beta-1" {
		t.Fatalf("RefuseBetas = %v", fresh)
	}
	kept := Betas(u, p, asked)
	if strings.Join(kept, ",") != "prompt-caching-2024-07-31" {
		t.Fatalf("Betas after refusal = %v", kept)
	}
}

func TestWave4RefusedThinkingAndVoidRooms(t *testing.T) {
	u := make(memUnfit)
	p := provider.Provider{ID: "anth"}

	var rt RefusedThinking
	body := []byte(`{"model":"claude-sonnet-4-6","messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"hmm","signature":"bad-sig"},{"type":"text","text":"ok"}]}]}`)
	errBody := []byte(`messages.0.content.0: Invalid signature in thinking block. The block is bound to a different conversation.`)
	if !rt.RefuseBound(u, p, errBody, body) {
		t.Fatal("expected RefuseBound to record bound thinking signature")
	}
	if rt.RefuseBound(u, p, errBody, body) {
		t.Fatal("expected duplicate RefuseBound to return false")
	}
	stripped := string(rt.WithoutRefused(p, body))
	if strings.Contains(stripped, "bad-sig") || !strings.Contains(stripped, `"ok"`) {
		t.Fatalf("WithoutRefused = %s", stripped)
	}

	var vr VoidRooms
	if !vr.Note(p, "unknown-reasoning-model", 8192) {
		t.Fatal("expected VoidRooms.Note to record VoidRoomUnknown")
	}
	if got := vr.Of(p.ID, "unknown-reasoning-model"); got != VoidRoomUnknown {
		t.Fatalf("VoidRooms.Of = %d, want %d", got, VoidRoomUnknown)
	}
	out, ok := vr.Apply(p, "unknown-reasoning-model", provider.Chat, []byte(`{"model":"unknown-reasoning-model","messages":[]}`))
	if !ok || !strings.Contains(string(out), `"max_tokens":32768`) {
		t.Fatalf("VoidRooms.Apply = %v, %s", ok, out)
	}
	vr.Forget(p.ID, "unknown-reasoning-model")
	if vr.Of(p.ID, "unknown-reasoning-model") != 0 || vr.Note(p, "unknown-reasoning-model", 4096) {
		t.Fatal("expected Forget tombstone to suppress further void-room fills")
	}
}

func TestWave4ThinkingHelpersPassthroughRootsAndToolLoop(t *testing.T) {
	u := make(memUnfit)
	p := provider.Provider{ID: "relay"}

	enBody, ok := WithThinkingEnabled([]byte(`{"model":"m","max_tokens":1,"temperature":0.7,"messages":[]}`))
	if !ok || !strings.Contains(string(enBody), `"budget_tokens":1024`) || strings.Contains(string(enBody), `"temperature"`) {
		t.Fatalf("WithThinkingEnabled = %v, %s", ok, enBody)
	}
	MarkThinkingNeeded(u, p, provider.Anthropic, "m", "wire-m")
	if u.Fits(p.ID, ThinkingNeeded("m"), provider.Anthropic) || u.Fits(p.ID, ThinkingNeeded("wire-m"), provider.Anthropic) {
		t.Fatal("MarkThinkingNeeded should record both logical and wire model names")
	}

	res := &http.Response{
		StatusCode: http.StatusBadRequest,
		Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"message":"The reasoning_content in the thinking mode must be passed back to the API"}}`)),
	}
	chatBody := []byte(`{"model":"ds","messages":[{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"ls","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c1","content":"ok"}]}`)
	if !RefuseThinkingBack(u, p, provider.Chat, chatBody, res) {
		t.Fatal("expected RefuseThinkingBack to trigger")
	}
	if filled := string(WithThinkingBack(u, p, provider.Chat, chatBody)); !strings.Contains(filled, `"reasoning_content"`) {
		t.Fatalf("WithThinkingBack = %s", filled)
	}

	field, matched := RefusedPassthrough([]byte(`unknown parameter: 'input[0].` + PassthroughKey + `.content_token_count'`))
	if !matched || field != "content_token_count" {
		t.Fatalf("RefusedPassthrough = %q, %v", field, matched)
	}
	u.MarkUnfit(p.ID, PassthroughRefused(field), provider.Responses)
	respBody := []byte(`{"input":[{"role":"user","` + PassthroughKey + `":{"turn":1,"content_token_count":5}}]}`)
	cleaned := string(WithoutRefusedPassthrough(u, p.ID, provider.Responses, respBody))
	if strings.Contains(cleaned, "content_token_count") || !strings.Contains(cleaned, `"turn":1`) {
		t.Fatalf("WithoutRefusedPassthrough = %s", cleaned)
	}

	folded, changed := ObjectRootsBody(provider.Anthropic, []byte(`{"tools":[{"name":"t","input_schema":{"anyOf":[{"type":"object","properties":{"a":{"type":"string"}}}]}}]}`))
	if !changed || strings.Contains(string(folded), `"anyOf"`) {
		t.Fatalf("ObjectRootsBody = %v, %s", changed, folded)
	}

	if !RefusesWhole(provider.Responses, []byte(`{"stream":false}`), []byte(`{"error":{"message":"Stream must be set to true"}}`)) {
		t.Fatal("expected RefusesWhole to detect stream-only refusal")
	}

	var msgs []Message
	for range ToolLoopRepeats {
		msgs = append(msgs,
			Message{Role: "assistant", Parts: []Part{{Kind: ToolCall, ID: "c1", Name: "read_file", Args: json.RawMessage(`{"path":"a.go"}`)}}},
			Message{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: "c1", Text: "same output"}}},
		)
	}
	loop, found := ToolLoopOf(msgs)
	if !found || !strings.Contains(loop.Why(), "read_file") || !strings.Contains(loop.Notice(LangZH), "连续 8 次") {
		t.Fatalf("ToolLoopOf = %+v, %v", loop, found)
	}
	if lang := ConversationLang(provider.Chat, []byte(`{"messages":[{"role":"user","content":"请帮我看看这个问题"}]}`)); lang != LangZH {
		t.Fatalf("ConversationLang = %q, want %q", lang, LangZH)
	}
}
