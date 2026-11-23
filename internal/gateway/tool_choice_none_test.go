package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// toolsOffNoTools is the same ask, tools off with none declared, in each
// client protocol magpie translates to Responses.
var toolsOffNoTools = []struct{ name, path, body string }{
	{"chat", "/v1/chat/completions", `{"model":"fake/m1","stream":false,"tool_choice":"none","messages":[{"role":"user","content":"hi"}]}`},
	{"anthropic", "/v1/messages", `{"model":"fake/m1","max_tokens":64,"tool_choice":{"type":"none"},"messages":[{"role":"user","content":"hi"}]}`},
	{"gemini", "/v1beta/models/fake/m1:generateContent", `{"toolConfig":{"functionCallingConfig":{"mode":"NONE"}},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`},
}

var noneReply = sse(
	`data: {"type":"response.created","response":{"id":"resp_n","status":"in_progress","output":[]}}`,
	`data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"item_id":"m1","delta":"OK"}`,
	`data: {"type":"response.completed","response":{"id":"resp_n","status":"completed","output":[]}}`)

// Provider plugins on Responses receive no lone tool_choice.
func TestToolsOffWithoutToolsNotSentToPlugins(t *testing.T) {
	var mu sync.Mutex
	var sent [][]byte
	pid := besideFake(t, "factory", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = append(sent, b)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, noneReply)
	}))
	for _, c := range toolsOffNoTools {
		t.Run(c.name, func(t *testing.T) {
			mu.Lock()
			sent = nil
			mu.Unlock()
			path := strings.Replace(c.path, "fake/m1", pid+"/fake-resp", 1)
			body := strings.Replace(c.body, "fake/m1", pid+"/fake-resp", 1)
			rec := httptest.NewRecorder()
			New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
			mu.Lock()
			defer mu.Unlock()
			if rec.Code != 200 || len(sent) != 1 || strings.Contains(string(sent[0]), `"tool_choice"`) {
				t.Errorf("%d %s\nplugin got %q", rec.Code, rec.Body, sent)
			}
		})
	}
}

// A vendor's Responses API is sent no tool_choice beside no tools, as
// before #3110: it has no use for one, and some turn it away.
func TestToolsOffWithoutToolsNotSentToVendor(t *testing.T) {
	for _, c := range toolsOffNoTools {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{t: t, reply: noneReply}
			setup(t, provider.Responses, f)
			code, out := post(t, c.path, c.body)
			if code != 200 || strings.Contains(string(f.got), `"tool_choice"`) {
				t.Errorf("%d %s\nupstream got %s", code, out, f.got)
			}
		})
	}
}

// When no tools are declared, each builder leaves out tool choice.
func TestToolsOffWithoutToolsPerBuilder(t *testing.T) {
	r := &Request{Model: "m", ToolChoice: "none", Messages: []Message{{Role: "user", Parts: []Part{{Kind: Text, Text: "hi"}}}}}
	gem, err := buildGemini(r, "upstream")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		body []byte
		want any
	}{
		{"responses", buildResponses(r, "upstream", "api.openai.com", false), nil},
		{"chat", buildChat(r, "upstream", "api.openai.com", false), nil},
		{"anthropic", buildAnthropic(r, "upstream"), nil},
		{"gemini", gem, nil},
		{"codeassist", buildCodeAssistSent(r, "upstream"), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var q map[string]any
			if err := json.Unmarshal(c.body, &q); err != nil {
				t.Fatalf("%v: %s", err, c.body)
			}
			if q["tool_choice"] != c.want || q["tools"] != nil || strings.Contains(string(c.body), "toolConfig") {
				t.Errorf("tool_choice = %v, want %v: %s", q["tool_choice"], c.want, c.body)
			}
		})
	}
	// a choice other than none, with no tools, still goes unsaid
	for _, choice := range []string{"", "auto"} {
		r.ToolChoice = choice
		if b := buildResponses(r, "upstream", "api.openai.com", false); strings.Contains(string(b), `"tool_choice"`) {
			t.Errorf("%q: %s", choice, b)
		}
	}
}

// A native Responses request forwards its allowed tools to the plugin.
func TestAllowedToolsReachesPlugin(t *testing.T) {
	var mu sync.Mutex
	var sent []byte
	pid := besideFake(t, "factory", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = b
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, noneReply)
	}))
	const choice = `{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"read_file"}]}`
	code, body := postTo(t, New(), "/v1/responses", `{"model":"`+pid+`/fake-resp","stream":true,"input":"hi","tools":[{"type":"function","name":"read_file","parameters":{"type":"object","properties":{}}}],"tool_choice":`+choice+`}`)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	mu.Lock()
	defer mu.Unlock()
	var got map[string]json.RawMessage
	if err := json.Unmarshal(sent, &got); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got["tool_choice"], choice)
}
