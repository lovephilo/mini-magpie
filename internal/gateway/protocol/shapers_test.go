package protocol

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNewIDUniqueUnderStillClock(t *testing.T) {
	at := time.Unix(1790000000, 0)
	t.Cleanup(SetIDClock(func() time.Time { return at }))
	seen := map[string]bool{}
	for range 128 {
		id := NewID()
		if seen[id] {
			t.Fatalf("duplicate ID %q", id)
		}
		seen[id] = true
	}
}

func TestPhaseTidyAndIDTidy(t *testing.T) {
	sse := "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"id\":\"m_added\",\"type\":\"message\"}}\n\n" +
		"data: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"id\":\"m_other\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[]}}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"r1\",\"status\":\"completed\",\"output\":[{\"id\":\"m_end\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[]}]}}\n\n"
	ids := &IDTidy{}
	phases := &PhaseTidy{SSE: true}
	out := phases.Write(ids.Write([]byte(sse)))
	out = append(out, phases.Write(ids.Flush())...)
	out = append(out, phases.Flush()...)
	s := string(out)
	if strings.Contains(s, "m_other") || strings.Contains(s, "m_end") {
		t.Fatalf("expected item IDs unified to m_added: %s", s)
	}
	if !strings.Contains(s, `"phase":"final_answer"`) {
		t.Fatalf("expected final_answer phase injected: %s", s)
	}
}

func TestResponsesEnumTidyAndCustomStream(t *testing.T) {
	enum := &ResponsesEnumTidy{}
	in := "event: keepalive\ndata: {}\n\nevent: codex.rate_limits\ndata: {}\n\nevent: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n"
	out := string(append(enum.Write([]byte(in)), enum.Flush()...))
	if strings.Contains(out, "codex.rate_limits") || !strings.Contains(out, ": keepalive") || !strings.Contains(out, `"delta":"hi"`) {
		t.Fatalf("unexpected ResponsesEnumTidy output: %q", out)
	}

	var cs CustomStream
	var got strings.Builder
	args := `{"input":"hello\nworld"}`
	for i := 0; i < len(args); i += 3 {
		got.WriteString(cs.Feed(args[i:min(i+3, len(args))]))
	}
	if got.String() != "hello\nworld" {
		t.Fatalf("CustomStream got %q", got.String())
	}
}

func TestToolBlocksPairedAndSaltedToolUseIDs(t *testing.T) {
	unpaired := []byte(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"ls","input":{}}]},{"role":"user","content":"next"}]}`)
	paired := ToolBlocksPaired(unpaired)
	if !bytes.Contains(paired, []byte(InterruptedTool)) {
		t.Fatalf("expected synthetic interrupted result: %s", paired)
	}

	salted := SaltCallID("fc_0", "salt1")
	raw, ok := UnsaltCallID(salted)
	if !ok || raw != "fc_0" {
		t.Fatalf("UnsaltCallID(%q) = %q, %v", salted, raw, ok)
	}
	tids := &ToolUseIDs{Seen: map[string]bool{"fc_0": true}, SSE: true}
	ev := []byte("data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"fc_0\",\"name\":\"ls\"}}\n\n")
	rewritten := string(append(tids.Write(ev), tids.Flush()...))
	if strings.Contains(rewritten, `"id":"fc_0"`) || !strings.Contains(rewritten, AnthropicIDMark) {
		t.Fatalf("expected duplicate tool_use id to be salted: %s", rewritten)
	}
}

func TestThinkingSigReasoningAndIDlessShapers(t *testing.T) {
	b, ok := UnsignedThinking(json.RawMessage(`{"type":"thinking","thinking":"x"}`))
	if !ok || !bytes.Contains(b, []byte(`"signature":""`)) {
		t.Fatalf("UnsignedThinking = %s, %v", b, ok)
	}
	rt := &ReasoningTidy{SSE: false}
	whole := []byte(`{"object":"response","output":[{"type":"reasoning","content":[{"type":"reasoning_text","text":"step 1"}],"encrypted_content":"vendor-seal"}]}`)
	out := append(rt.Write(whole), rt.Flush()...)
	if bytes.Contains(out, []byte("vendor-seal")) || !bytes.Contains(out, []byte("summary_text")) {
		t.Fatalf("ReasoningTidy did not rewrite reasoning item: %s", out)
	}
	idless := []byte(`{"input":[{"type":"reasoning","summary":[]},{"type":"message","role":"user","content":"hi"}]}`)
	stripped := WithoutIDlessReasoning(idless)
	if bytes.Contains(stripped, []byte(`"reasoning"`)) {
		t.Fatalf("WithoutIDlessReasoning kept idless reasoning: %s", stripped)
	}
}

func TestGeminiSigStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(SetSigDir(func() string { return dir }))
	t.Cleanup(SetSigPruneTick(0))
	sig := "thought-signature-sample-payload"
	key := KeepSignature(sig)
	if key == "" || KeptSignature(key) != sig {
		t.Fatalf("KeepSignature/KeptSignature failed: key=%q", key)
	}
	NoteSigner(sig, "vertex")
	if SignerOf(sig) != "vertex" || !ForeignSignature(sig, "aistudio") || ForeignSignature(sig, "vertex") {
		t.Fatalf("SignerOf/ForeignSignature mismatch: %q", SignerOf(sig))
	}
}
