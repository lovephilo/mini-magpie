package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/usage"
)

// An explicit path for a registered client preserves the route, query,
// and caller identity. Retired aliases require a registered client.
func TestAgentInPath(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	// package agent lists the agents (usage.Agents), and isn't linked here
	was := usage.PluginAgents
	usage.PluginAgents = func() []usage.Known {
		return []usage.Known{{ID: "opencode", Names: []string{"opencode"}, UA: []string{"opencode"}}}
	}
	t.Cleanup(func() { usage.PluginAgents = was })
	var seen *http.Request
	h := lanGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r }))
	call := func(path string) *http.Request {
		seen = nil
		r := httptest.NewRequest("POST", "http://127.0.0.1:3425"+path, nil)
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("User-Agent", "opencode/1.14.20 ai-sdk/provider-utils/3.0.20 runtime/bun/1.3.13")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if seen == nil {
			t.Fatalf("%s: not served", path)
		}
		return seen
	}
	for _, id := range []string{"opencode"} {
		r := call(AgentPath + id + "/v1/chat/completions?x=1")
		if r.URL.Path != "/v1/chat/completions" || r.URL.RawQuery != "x=1" || r.RequestURI != "/v1/chat/completions?x=1" {
			t.Errorf("%s served at %q (%q)", id, r.URL.Path, r.RequestURI)
		}
		if got := agentOf(r); got != id {
			t.Errorf("agent %q, want %s", got, id)
		}
	}
	if got := agentOf(call("/v1/chat/completions")); got != "opencode" {
		t.Errorf("without the path: agent %q, want opencode", got)
	}
	for _, p := range []string{"/agent/nobody/v1/models", "/agent/openbot/v1/models", "/agent/obsidian/v1/models", "/agent/craft-agents/v1/models", "/agent//v1/models", "/agent/"} {
		if r := call(p); r.URL.Path != p || agentOf(r) != "opencode" {
			t.Errorf("%s: served at %q as %q", p, r.URL.Path, agentOf(r))
		}
	}
	if got := AgentURL("http://127.0.0.1:3425/", "opencode"); got != "http://127.0.0.1:3425/agent/opencode" {
		t.Errorf("AgentURL: %q", got)
	}
}
