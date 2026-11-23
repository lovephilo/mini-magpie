package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// issue1533 reproduces the reported compaction with the plugin's model id.
const issue1533 = `{
    "model": "fakeco/fake-gemini",
    "stream": true,
    "store": false,
    "max_output_tokens": 64,
    "reasoning": {"effort": "none"},
    "input": [
      {
        "type": "message",
        "role": "user",
        "content": [{"type": "input_text", "text": "Read a sample file."}]
      },
      {
        "type": "function_call",
        "name": "read_sample",
        "call_id": "call_diagnostic_1",
        "arguments": "{\"path\":\"sample.txt\"}"
      },
      {
        "type": "function_call_output",
        "call_id": "call_diagnostic_1",
        "output": "Sample file content: hello."
      },
      {"type": "compaction_trigger"}
    ]
  }`

// The plugin's Gemini fetch receives a final user turn and a separate
// turn for the compaction prompt after a tool response.
func TestPluginGeminiNeverAskedEndingWithModel(t *testing.T) {
	bun := testenv.Bun(t)
	fresh(t)
	t.Setenv("MAGPIE_BUN", bun)
	t.Cleanup(plugin.Settle)

	var mu sync.Mutex
	var bodies []map[string]any
	refused := 0
	testenv.FakeVendor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var q map[string]any
		json.Unmarshal(b, &q)
		mu.Lock()
		bodies = append(bodies, q)
		mu.Unlock()
		contents := gjson.GetBytes(b, "contents").Array()
		if len(contents) > 0 && contents[len(contents)-1].Get("role").String() == "model" || geminiMixesResponseAndText(b) {
			mu.Lock()
			refused++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, geminiModelLast)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"candidates":[{"content":{"role":"model","parts":[{"text":"summary"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1}}`+"\n\n")
	}))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("../plugin/testdata/fake/index.js")
	if _, err := plugin.Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.Providers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.APIKey(ctx, "fakeco", 0, nil, "k1", plugin.NewAccount); err != nil {
		t.Fatal(err)
	}

	const model = `"model":"fakeco/fake-gemini"`
	const history = `{"type":"message","role":"user","content":[{"type":"input_text","text":"fix the bug"}]},` +
		`{"type":"function_call","name":"shell","arguments":"{\"command\":[\"ls\"]}","call_id":"call_1"},` +
		`{"type":"function_call_output","call_id":"call_1","output":"main.go"},` +
		`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Fixed it in main.go."}]}`
	s := New()
	for i, c := range []struct {
		name, path, body, want string
	}{
		{"codex compaction after the model's reply", CodexPath + "/responses",
			`{` + model + `,"instructions":"You are Codex.","stream":true,"tools":[{"type":"function","name":"shell","parameters":{"type":"object","properties":{}}}],"input":[` + history + `,{"type":"compaction_trigger"}]}`,
			codexCompactPrompt},
		{"codex turn ending with the assistant's message", CodexPath + "/responses",
			`{` + model + `,"instructions":"You are Codex.","stream":true,"input":[` + history + `]}`,
			continueText},
		{"codex compaction after a tool's output", CodexPath + "/responses", issue1533, codexCompactPrompt},
		{"compaction after a tool's output on /v1/responses", "/v1/responses", issue1533, codexCompactPrompt},
	} {
		var rec *httptest.ResponseRecorder
		if c.path == CodexPath+"/responses" {
			rec = codexPostTo(s, c.body)
		} else {
			rec = httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body)))
		}
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "model turn") {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
			continue
		}
		mu.Lock()
		last, sent, no := bodies[len(bodies)-1], len(bodies), refused
		mu.Unlock()
		// asked once, and never in a shape the vendor turns away: a
		// refusal a retry gets past still rests the account (plugins#734)
		if sent != i+1 || no != 0 {
			t.Errorf("%s: the vendor was asked %d times for %d requests, %d of them refused", c.name, sent, i+1, no)
		}
		role, text := lastTurn(t, last["contents"])
		if role != "user" || !strings.Contains(text, c.want) {
			t.Errorf("%s: the plugin's vendor was asked ending with %s %q, want user %q", c.name, role, text, c.want)
		}
	}
}
