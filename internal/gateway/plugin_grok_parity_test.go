package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/testenv"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// besideFake installs the fake plugin as the plugin of the built-in id,
// not moved onto it (id-plugin beside the built-in), signed in with a
// key, its requests going to up; it gives the provider's id.
func besideFake(t *testing.T, id string, up http.Handler) string {
	t.Helper()
	bun := testenv.Bun(t)
	fresh(t)
	t.Setenv("MAGPIE_BUN", bun)
	t.Setenv("FAKE_ID", id)
	t.Setenv("FAKE_RESPONSES", "1")
	t.Cleanup(plugin.Settle)
	testenv.FakeVendor(t, up)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("../plugin/testdata/fake/index.js")
	if _, err := plugin.Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.Providers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.APIKey(ctx, id, 0, nil, "k1", plugin.NewAccount); err != nil {
		t.Fatal(err)
	}
	pid := provider.PluginID(id)
	if p, err := provider.Find(pid); err != nil || !p.IsPlugin() || p.PluginProvider() != id {
		t.Fatalf("Find(%s) = %+v, %v", pid, p, err)
	}
	return pid
}

// Kiro's plugin beside the built-in (kiro-plugin) counts by estimate, as
// the built-in and the moved plugin do: the vendor isn't asked.
func TestPluginBesideBuiltinCountsByEstimate(t *testing.T) {
	up := &countAsked{}
	pid := besideFake(t, "kiro", up)
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/messages/count_tokens",
		strings.NewReader(`{"model":"`+pid+`/fake-claude","messages":[{"role":"user","content":"hello there"}]}`)))
	if n := estimated(t, rec); n == 999 || len(up.asked()) > 0 {
		t.Fatalf("the vendor was asked to count: %v, %d", up.asked(), n)
	}
}

// A non-streaming Responses request to the Grok plugin, an account that
// only streams, is relayed streamed and given back whole (plugins#112): the
// hosted x_search reaches the vendor, and its custom_tool_call items, the
// response's tools and its usage details reach the client. A translation
// dropped all three, so Grok answered without searching.
func TestGrokPluginNonStreamKeepsHostedTools(t *testing.T) {
	var mu sync.Mutex
	var sent []map[string]any
	call := `{"type":"custom_tool_call","id":"ctc_1","call_id":"xs_1","name":"x_keyword_search","input":"{\"query\":\"magpie\"}","status":"completed"}`
	msg := `{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Found it.","annotations":[]}]}`
	done := `{"id":"r1","object":"response","status":"completed","model":"grok-4.7","tools":[{"type":"x_search"}],"output":[` + call + `,` + msg + `],"usage":{"input_tokens":50,"output_tokens":7,"total_tokens":57,"server_side_tool_usage_details":{"web_search_calls":0,"x_search_calls":1}}}`
	pid := besideFake(t, "grok", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var q map[string]any
		json.Unmarshal(b, &q)
		mu.Lock()
		sent = append(sent, q)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","object":"response","status":"in_progress","output":[]}}`,
			`event: response.output_item.done`+"\n"+`data: {"type":"response.output_item.done","output_index":0,"item":`+call+`}`,
			`event: response.output_item.done`+"\n"+`data: {"type":"response.output_item.done","output_index":1,"item":`+msg+`}`,
			`event: response.completed`+"\n"+`data: {"type":"response.completed","response":`+done+`}`))
	}))
	body := `{"model":"` + pid + `/fake-resp","stream":false,"tools":[{"type":"x_search"}],"input":"What do people say about magpie?"}`
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type %q: %s", ct, rec.Body)
	}
	mu.Lock()
	if len(sent) != 1 {
		t.Fatalf("asked %d times", len(sent))
	}
	q := sent[0]
	mu.Unlock()
	if q["stream"] != true {
		t.Fatalf("the plugin was asked stream=%v", q["stream"])
	}
	if tools, _ := json.Marshal(q["tools"]); string(tools) != `[{"type":"x_search"}]` {
		t.Fatalf("the plugin was offered %s", tools)
	}
	var res struct {
		Object string           `json:"object"`
		Tools  []map[string]any `json:"tools"`
		Output []map[string]any `json:"output"`
		Usage  struct {
			Details map[string]any `json:"server_side_tool_usage_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	if res.Object != "response" || len(res.Tools) != 1 || res.Tools[0]["type"] != "x_search" {
		t.Fatalf("tools %v: %s", res.Tools, rec.Body)
	}
	if len(res.Output) != 2 || res.Output[0]["type"] != "custom_tool_call" || res.Output[0]["name"] != "x_keyword_search" || res.Output[1]["type"] != "message" {
		t.Fatalf("output %v", res.Output)
	}
	if res.Usage.Details["x_search_calls"] != float64(1) {
		t.Fatalf("usage details %v", res.Usage.Details)
	}
	// and the stream's usage is what the request is counted at
	recs := usage.Load(time.Time{})
	if len(recs) == 0 || recs[len(recs)-1].Input != 50 || recs[len(recs)-1].Output != 7 {
		t.Fatalf("recorded %+v", recs)
	}
}

// A stream that ends before its response.completed is a 502 to a client
// that asked for one body, never an empty 200 (TestNonStreamEndedShort's,
// for the relayed path, plugins#112).
func TestGrokPluginNonStreamEndedShort(t *testing.T) {
	pid := besideFake(t, "grok", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","object":"response","status":"in_progress","output":[]}}`,
			`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"Found"}`))
	}))
	body := `{"model":"` + pid + `/fake-resp","stream":false,"input":"hi"}`
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body)))
	if rec.Code != 502 || !strings.Contains(rec.Body.String(), "ended before it was complete") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// A gathered stream whose last line the upstream never ended, its
// response.completed with no newline after it, is still read whole: a
// relayed stream holds an unended line back from the client (#2580), but
// what is gathered is read here, every byte of it.
func TestGrokPluginNonStreamLastLineUnended(t *testing.T) {
	done := `{"id":"r1","object":"response","status":"completed","model":"grok-4.7","output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Found it.","annotations":[]}]}],"usage":{"input_tokens":5,"output_tokens":3,"total_tokens":8}}`
	pid := besideFake(t, "grok", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","object":"response","status":"in_progress","output":[]}}`)+
			`event: response.completed`+"\n"+`data: {"type":"response.completed","response":`+done+`}`)
	}))
	body := `{"model":"` + pid + `/fake-resp","stream":false,"input":"hi"}`
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Found it.") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// A stream whose response.completed names no output, and which sent no
// output_item.done either, still gives the client the text it streamed.
func TestGatheredTextOnlyStream(t *testing.T) {
	g := &gathered{h: http.Header{}, status: 200}
	g.h.Set("Content-Type", "text/event-stream")
	io.WriteString(g, sse(
		`data: {"type":"response.created","response":{"id":"r1","model":"m"}}`,
		`data: {"type":"response.output_text.delta","delta":"po"}`,
		`data: {"type":"response.output_text.delta","delta":"ng"}`,
		`data: {"type":"response.completed","response":{"id":"r1","object":"response","status":"completed","usage":{"input_tokens":7,"output_tokens":1}}}`))
	rec := httptest.NewRecorder()
	if code, _ := g.finish(rec, provider.Provider{Name: "p"}, true, "", ""); code != 200 {
		t.Fatalf("%d %s", code, rec.Body)
	}
	var res struct {
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &res) != nil || len(res.Output) != 1 || res.Output[0].Type != "message" || len(res.Output[0].Content) != 1 || res.Output[0].Content[0].Text != "pong" {
		t.Fatalf("%s", rec.Body)
	}
}
