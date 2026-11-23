package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestLegacyDeletedConversationAfterNewRequest(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const client, id, secret = "legacy-client", "legacy-after", "old deleted content"
	at := time.Now().Add(-2 * time.Hour)
	appendTurn := func(when time.Time, text string) {
		t.Helper()
		usage.Append(usage.Record{Time: when, Agent: client, Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
		if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: id, Time: when, Input: []sessions.Part{{Role: "user", Kind: "text", Text: text}}}); err != nil {
			t.Fatal(err)
		}
	}
	appendTurn(at, secret)
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{client: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if w := request("/api/sessions?limit=20"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), secret) {
		t.Fatalf("expected original title before deletion: %d %s", w.Code, w.Body)
	}
	marker, err := json.Marshal([]map[string]any{{"agent": "pi", "id": id, "last": at}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "gateway-sessions-hidden.json"), marker, 0o600); err != nil {
		t.Fatal(err)
	}
	appendTurn(at.Add(time.Hour), "new visible content")
	routeKey := client + ":" + id
	if got := withGatewayTitles(map[string]string{}, []string{routeKey})[routeKey]; got != "new visible content" {
		t.Fatalf("route/context title crossed deletion boundary: %q", got)
	}
	for _, path := range []string{
		"/api/sessions?limit=20",
		"/api/sessions/manage?agent=pi",
		"/api/sessions/transcript?agent=pi&id=" + id,
		"/api/sessions/markdown?agent=pi&id=" + id,
		"/api/sessions/one?key=pi:" + id,
		"/api/sessions/overview?days=0",
	} {
		w := request(path)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "new visible content") || strings.Contains(w.Body.String(), secret) {
			t.Fatalf("new request exposed old recording at %s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := request("/api/sessions/search?agent=pi&q=new"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), id) || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("search missed new content: %d %s", w.Code, w.Body)
	}
	if w := request("/api/sessions/search?agent=pi&q=old"); strings.Contains(w.Body.String(), id) || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("search found deleted text: %d %s", w.Code, w.Body)
	}
	if err := os.Remove(filepath.Join(settings.Dir(), "gateway-sessions-hidden.json")); err != nil {
		t.Fatal(err)
	}
	if w := request("/api/sessions?limit=20"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), secret) {
		t.Fatalf("title cache did not refresh after marker removal: %d %s", w.Code, w.Body)
	}
}
