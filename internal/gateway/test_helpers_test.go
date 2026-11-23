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

// desktopCodeUA is the Claude Code of Desktop's Code tab, made of the
// version and entrypoint Desktop runs it with (2.1.295, CLAUDE_CODE_ENTRYPOINT
// claude-desktop-3p) in Claude Code's User-Agent form.
const desktopCodeUA = "claude-cli/2.1.295 (external, claude-desktop-3p, agent-sdk/0.3.295)"

// desktopSubagentUpstream records only message and count requests. Its
// lock also covers reads, since a fake's handlers run on other goroutines.
type desktopSubagentUpstream struct {
	mu          sync.Mutex
	model, path string
}

func (u *desktopSubagentUpstream) seen() (string, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.model, u.path
}

// desktopSubagentSetup is a provider serving m1, m2 and m3 on a fake
// Anthropic upstream that notes the model and path of the last request.
func desktopSubagentSetup(t *testing.T) *desktopSubagentUpstream {
	t.Helper()
	fresh(t)
	noRests()
	t.Cleanup(noRests)
	u := &desktopSubagentUpstream{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" && r.URL.Path != "/v1/messages/count_tokens" {
			w.WriteHeader(404)
			return
		}
		body, _ := io.ReadAll(r.Body)
		model := modelOf(body)
		u.mu.Lock()
		u.model, u.path = model, r.URL.Path
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/count_tokens") {
			io.WriteString(w, `{"input_tokens":12}`)
			return
		}
		io.WriteString(w, `{"id":"reply","type":"message","role":"assistant","model":"`+model+`","content":[{"type":"text","text":"on it"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":1}}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Anthropic: up.URL, Models: []string{"m1", "m2", "m3"}}); err != nil {
		t.Fatal(err)
	}
	return u
}

// desktopSubagentAsk sends a request shaped like one of Desktop's Claude
// Code: its key, User-Agent and session, a subagent's agent id when sub is
// set, and Claude Code's tools when tools is.
func desktopSubagentAsk(t *testing.T, s *Server, key, model, sub, path string, tools bool, uas ...string) {
	t.Helper()
	body := map[string]any{"model": model, "max_tokens": 200, "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	if tools {
		body["tools"] = []any{map[string]any{"name": "Bash", "input_schema": map[string]any{"type": "object"}}}
	}
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
	r.Header.Set("x-api-key", key)
	ua := desktopCodeUA
	if len(uas) != 0 {
		ua = uas[0]
	}
	r.Header.Set("User-Agent", ua)
	r.Header.Set("x-claude-code-session-id", "lead-session")
	if sub != "" {
		r.Header.Set("x-claude-code-agent-id", sub)
		r.Header.Set("x-claude-code-parent-agent-id", "parent-agent")
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s: %d %s", model, w.Code, w.Body.String())
	}
}

// dshSetup is a provider serving m1, m2 and m3 on a fake Anthropic
// upstream that notes the model of the last request, and streams its
// reply when asked to: the gateway streams a translated request.
func dshSetup(t *testing.T) *desktopSubagentUpstream {
	t.Helper()
	fresh(t)
	return fakeServing(t)
}

// fakeServing is dshSetup's provider in whatever home the test has set up.
func fakeServing(t *testing.T) *desktopSubagentUpstream {
	t.Helper()
	noRests()
	t.Cleanup(noRests)
	u := &desktopSubagentUpstream{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		model := modelOf(body)
		u.mu.Lock()
		u.model, u.path = model, r.URL.Path
		u.mu.Unlock()
		var in struct{ Stream bool }
		json.Unmarshal(body, &in)
		if !in.Stream {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"reply","type":"message","role":"assistant","model":"`+model+`","content":[{"type":"text","text":"on it"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":1}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range []string{
			`event: message_start` + "\n" + `data: {"type":"message_start","message":{"id":"reply","type":"message","role":"assistant","model":"` + model + `","content":[],"usage":{"input_tokens":7,"output_tokens":0}}}`,
			`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"on it"}}`,
			`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":0}`,
			`event: message_delta` + "\n" + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`event: message_stop` + "\n" + `data: {"type":"message_stop"}`,
		} {
			io.WriteString(w, e+"\n\n")
		}
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Anthropic: up.URL, Models: []string{"m1", "m2", "m3"}}); err != nil {
		t.Fatal(err)
	}
	return u
}
