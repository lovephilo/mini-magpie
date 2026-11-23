package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Every Claude Code subagent's turn, Desktop's or a terminal's, keeps the
// id it was sent with, as the trace's subagentId the Routing page tags.
// Kind stays empty. The lead's turns, a subagent's tool-less helper calls
// and a blank id carry none.
func TestSubagentTurnTagged(t *testing.T) {
	for _, tc := range []struct {
		name, key, sub string
		tools          bool
		want           string
	}{
		{"desktop", "claude-desktop", "worker", true, "worker"},
		{"terminal", "claude", "worker", true, "worker"},
		{"trimmed", "claude", "  worker  ", true, "worker"},
		{"lead", "claude-desktop", "", true, ""},
		{"helper", "claude-desktop", "worker", false, ""},
		{"terminal helper", "claude", "worker", false, ""},
		{"blank", "claude-desktop", " ", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setup(t, provider.Anthropic, &fake{t: t, reply: ccRelayReply, ctype: "text/event-stream"})
			s := New()
			request := map[string]any{"model": "fake/m1", "max_tokens": 200, "messages": []map[string]any{{"role": "user", "content": "hi"}}}
			if tc.tools {
				request["tools"] = []map[string]any{{"name": "Bash", "input_schema": map[string]any{"type": "object"}}}
			}
			encoded, _ := json.Marshal(request)
			req := httptest.NewRequest("POST", "/v1/messages", bytes.NewReader(encoded))
			req.Header.Set("x-api-key", TokenFor(tc.key))
			req.Header.Set("x-claude-code-agent-id", tc.sub)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			r := lastRoute(s)
			if r.SubagentID != tc.want || r.Kind != "" {
				t.Fatalf("subagentId %q kind %q, want %q and no kind", r.SubagentID, r.Kind, tc.want)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(b), `"subagentId":"worker"`); got != (tc.want != "") {
				t.Fatalf("route JSON %s", b)
			}
		})
	}
}

// A call that names a kind keeps its own tag: the subagent id on it adds
// none.
func TestSubagentTurnKindFirst(t *testing.T) {
	setup(t, provider.Anthropic, &fake{t: t, reply: ccRelayReply, ctype: "text/event-stream"})
	s := New()
	req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(
		`{"model":"fake/m1","max_tokens":200,"messages":[{"role":"user","content":"hi"}],"tools":[{"name":"Bash","input_schema":{"type":"object"}}]}`))
	req.Header.Set("x-api-key", Token+"-claude-desktop")
	req.Header.Set("x-claude-code-agent-id", "worker")
	req.Header.Set("x-openai-subagent", "review")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if r := lastRoute(s); r.Kind != "review" || r.SubagentID != "" {
		t.Fatalf("kind %q subagentId %q", r.Kind, r.SubagentID)
	}
}

// A day's history keeps the id, gzipped too, and a route kept before the id
// was has none.
func TestHistoryKeepsSubagentID(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := historyNoon(t)
	saveRoute(Route{ID: 1, Time: now, Agent: "claude-desktop", SubagentID: "worker", Done: true})
	saveRoute(Route{ID: 2, Time: now, Agent: "claude-desktop", Done: true})
	pruneHistory(HistoryDir(), now.AddDate(0, 0, 1))
	_, routes, _ := History(now.Format(dayForm))
	if len(routes) != 2 || routes[0].SubagentID != "worker" || routes[1].SubagentID != "" {
		t.Fatalf("history: %+v", routes)
	}
}

// A request without a subagent ID does not need to parse its tools.
func TestSubagentTurnDoesNotDecode(t *testing.T) {
	tools := []byte(`{"tools":[{"name":"Bash"}]}`)
	r := httptest.NewRequest("POST", "/v1/messages", nil)
	headers := testing.AllocsPerRun(10, func() { subagentOf(r.Header) })
	allocs := testing.AllocsPerRun(10, func() {
		if got := subagentTurnOf(r, "", tools); got != "" {
			t.Fatalf("unexpected subagent %q", got)
		}
	})
	if allocs > headers {
		t.Fatalf("allocated %g times, reading the headers %g", allocs, headers)
	}
}
