package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// A plugin can identify a client after its calls were already recorded.
// Cached usage and sessions must follow the registry while the conversation
// remains readable from the original recording identity.
func TestGatewayHistoryFollowsAgentPluginRegistration(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"reply","object":"chat.completion","model":"m","choices":[{"message":{"role":"assistant","content":"recorded answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	}))
	t.Cleanup(upstream.Close)
	if err := provider.Save(provider.Provider{ID: "fixture", Name: "Fixture", Chat: upstream.URL, Key: "k", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const client, agentID, id = "review-client", "review-agent", "plugin-history"
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"fixture/m","messages":[{"role":"user","content":"original question"}]}`))
	req.Header.Set("User-Agent", client+"/1")
	req.Header.Set(gateway.SessionHeader, id)
	w := httptest.NewRecorder()
	gateway.New().Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("gateway: %d %s", w.Code, w.Body)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	var listTag string
	check := func(want string) {
		t.Helper()
		sum := usage.Summarize(usage.All)
		if len(sum.Agents) != 1 || sum.Agents[0].ID != want || sum.Agents[0].Calls != 1 {
			t.Fatalf("summary as %s: %+v", want, sum.Agents)
		}
		page := usage.QueryPage(usage.All, usage.Filter{Agent: want}, 0, 20)
		if page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].Agent != want {
			t.Fatalf("requests as %s: %+v", want, page)
		}
		g, ok := usage.GatewaySessionByID(want, id, nil)
		if !ok || g.Agent != want || g.Input != 3 {
			t.Fatalf("session as %s: %+v, found %v", want, g, ok)
		}
		if vias := usage.Vias(time.Time{}).Of(want + "|" + id); len(vias) != 1 {
			t.Fatalf("routing sources as %s: %+v", want, vias)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/transcript?agent="+want+"&id="+id, nil))
		var tr sessions.Transcript
		if err := json.Unmarshal(w.Body.Bytes(), &tr); err != nil || w.Code != http.StatusOK || tr.Captured != 1 || len(tr.Parts) != 2 || tr.Parts[0].Text != "original question" {
			t.Fatalf("transcript as %s: %d %s, %v", want, w.Code, w.Body, err)
		}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/search?agent="+want+"&q=original", nil))
		var found struct {
			Hits []struct {
				ID string `json:"id"`
			} `json:"hits"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &found); err != nil || w.Code != http.StatusOK || len(found.Hits) != 1 || found.Hits[0].ID != id {
			t.Fatalf("search as %s: %d %s, %v", want, w.Code, w.Body, err)
		}
		w = httptest.NewRecorder()
		list := httptest.NewRequest("GET", "/api/sessions?limit=20", nil)
		list.Header.Set("X-Magpie-Had", listTag)
		mux.ServeHTTP(w, list)
		var listed struct {
			Sessions []struct {
				Agent string `json:"agent"`
				ID    string `json:"id"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || w.Code != http.StatusOK || w.Header().Get("X-Magpie-Same") == "1" || len(listed.Sessions) != 1 || listed.Sessions[0].Agent != want || listed.Sessions[0].ID != id || !strings.Contains(w.Body.String(), "original question") {
			t.Fatalf("conditional session list as %s: %d %s (%v)", want, w.Code, w.Body, err)
		}
		listTag = w.Header().Get("X-Magpie-Tag")
		if listTag == "" {
			t.Fatal("session list returned no cache tag")
		}
	}
	check(client) // warm all the views before the plugin is installed
	installAgentFixture(t, `
export const agent = { id: "review-agent", name: "Review Agent", aliases: ["review-client"], ua: ["review-client"], config: "~/.review-agent.json" };
export function connect() { return { enabled: true }; }
`)
	if a, err := agent.Find(agentID); err != nil || a.ID != agentID {
		t.Fatalf("plugin not registered: %+v, %v", a, err)
	}
	check(agentID)
	installed := plugin.Load().Plugins
	if len(installed) != 1 {
		t.Fatalf("installed plugins: %+v", installed)
	}
	module := filepath.Join(installed[0].Spec, "agent.js")
	writeAgentTestFile(t, module, `
export const agent = { id: "review-agent", name: "Review Agent", aliases: ["another-client"], ua: ["another-client"], config: "~/.review-agent.json" };
export function connect() { return { enabled: true }; }
`)
	agentplug.Reload()
	check(client)
	writeAgentTestFile(t, module, `
export const agent = { id: "review-agent", name: "Review Agent", aliases: ["review-client"], ua: ["review-client"], config: "~/.review-agent.json" };
export function connect() { return { enabled: true }; }
`)
	agentplug.Reload()
	check(agentID)
	if err := plugin.SetOff(installed[0].Spec, true); err != nil {
		t.Fatal(err)
	}
	agentplug.Reload()
	check(client)

	// A previously recorded session remains deletable and recoverable after
	// a plugin claims its client name. Use an old request so it isn't active.
	const oldID = "old-plugin-history"
	at := time.Now().Add(-2 * time.Hour)
	usage.Append(usage.Record{Time: at, Agent: client, Session: oldID, Provider: "fixture", Model: "m", Input: 1, Status: http.StatusOK})
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: oldID, Time: at,
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: "older question"}}}); err != nil {
		t.Fatal(err)
	}
	if err := plugin.SetOff(installed[0].Spec, false); err != nil {
		t.Fatal(err)
	}
	agentplug.Reload()
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/delete", strings.NewReader(`{"agent":"review-agent","ids":["old-plugin-history"]}`)))
	var deleted struct {
		Deleted []string `json:"deleted"`
		Refused []any    `json:"refused"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &deleted); err != nil || w.Code != http.StatusOK || len(deleted.Deleted) != 1 || len(deleted.Refused) != 0 {
		t.Fatalf("delete old recording: %d %s, %v", w.Code, w.Body, err)
	}
	if tr, err := sessions.GatewayTranscript(client, oldID); err != nil || tr.Captured != 0 {
		t.Fatalf("old recording not moved: %+v, %v", tr, err)
	}
	trash := sessions.Trash()
	if len(trash) != 1 {
		t.Fatalf("trash: %+v", trash)
	}
	body, err := json.Marshal(map[string]string{"key": trash[0].Key})
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/restore", strings.NewReader(string(body))))
	if w.Code != http.StatusOK {
		t.Fatalf("restore old recording: %d %s", w.Code, w.Body)
	}
	if tr, err := sessions.GatewayTranscript(client, oldID); err != nil || tr.Captured != 1 || len(tr.Parts) != 1 || tr.Parts[0].Text != "older question" {
		t.Fatalf("restored old recording: %+v, %v", tr, err)
	}
}
