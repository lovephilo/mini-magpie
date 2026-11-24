package codexwire

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestCodexToolNameAndStrict(t *testing.T) {
	if got := CodexToolName("plain_tool-1.0"); got != "plain_tool-1.0" {
		t.Fatalf("valid name changed: %q", got)
	}
	bad := CodexToolName("bad tool:name")
	if bad == "bad tool:name" || strings.ContainsAny(bad, " :") {
		t.Fatalf("invalid name not sanitized: %q", bad)
	}
	back := CodexToolNamesBack([]string{"plain_tool", "bad tool:name"})
	if back[bad] != "bad tool:name" || len(back) != 1 {
		t.Fatalf("unexpected back map: %v", back)
	}

	req := map[string]any{
		"tools": []any{
			map[string]any{
				"type":   "function",
				"name":   "calc",
				"strict": true,
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"x": map[string]any{
							"oneOf": []any{
								map[string]any{"type": "string"},
								map[string]any{"type": "number"},
							},
						},
					},
					"required":             []any{"x"},
					"additionalProperties": false,
				},
			},
		},
	}
	if !FixToolStrict(req) {
		t.Fatal("expected oneOf converted to anyOf")
	}
	tool := req["tools"].([]any)[0].(map[string]any)
	if tool["strict"] != true {
		t.Fatalf("expected strict preserved after oneOf->anyOf: %+v", tool)
	}
}

func TestSetBodyLetGoAndZstdCompression(t *testing.T) {
	t.Cleanup(CodexZstdForTests(true))
	const base = "https://chatgpt.com/backend-api/codex"
	req, err := http.NewRequest(http.MethodPost, base+"/responses", nil)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(strings.Repeat(`{"model":"gpt-5.5","input":"hello"}`, 40))
	n := CodexCompressed(req, payload, base)
	if n >= len(payload) || req.Header.Get("Content-Encoding") != "zstd" {
		t.Fatalf("expected compressed turn: n=%d orig=%d enc=%q", n, len(payload), req.Header.Get("Content-Encoding"))
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	got, err := dec.DecodeAll(raw, nil)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("round-trip mismatch: err=%v len=%d", err, len(got))
	}
	LetGo(req)
	if _, err := req.GetBody(); err == nil {
		t.Fatal("expected GetBody to fail after LetGo")
	}
}

func TestBodyShapesResponsesRequest(t *testing.T) {
	in := []byte(`{"model":"gpt-5.5","instructions":"Be concise.","max_output_tokens":500,"input":[{"role":"user","content":"hi"}]}`)
	out := Body(in)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("unmarshal shaped body: %v", err)
	}
	if m["store"] != false || m["stream"] != true {
		t.Fatalf("expected store=false stream=true: %v", m)
	}
	if _, has := m["max_output_tokens"]; has {
		t.Fatal("expected max_output_tokens stripped")
	}
	if m["prompt_cache_key"] == "" {
		t.Fatal("expected prompt_cache_key populated")
	}
}
