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

// A legacy deletion hid only the displayed identity, leaving the actual
// client's recording in place. While that mapping remains, its text must
// not be read without a restore.
func TestLegacyMappedDeletionDoesNotExposeRecording(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	letGoStats()
	t.Cleanup(func() { letGoStats() })
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const client, id, secret = "legacy-client", "legacy-deleted", "legacy private conversation"
	at := time.Now().Add(-2 * time.Hour)
	usage.Append(usage.Record{Time: at, Agent: client, Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
	// The old delete may also have counted Pi requests, even though the Pi
	// recording was already moved and the mapped client's was left behind.
	usage.Append(usage.Record{Time: at, Agent: "pi", Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: id, Time: at,
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: secret}}}); err != nil {
		t.Fatal(err)
	}
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{client: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	warm := httptest.NewRecorder()
	mux.ServeHTTP(warm, httptest.NewRequest("GET", "/api/sessions/overview?days=0", nil))
	if warm.Code != http.StatusOK || !strings.Contains(warm.Body.String(), secret) {
		t.Fatalf("expected title before deletion: %d %s", warm.Code, warm.Body)
	}
	marker, err := json.Marshal([]map[string]any{{"agent": "pi", "id": id, "last": at}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "gateway-sessions-hidden.json"), marker, 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(agent string) {
		t.Helper()
		for _, path := range []string{
			"/api/sessions?limit=20",
			"/api/sessions/overview?days=0",
			"/api/sessions/manage?agent=" + agent,
			"/api/sessions/search?agent=" + agent + "&q=legacy",
			"/api/sessions/transcript?agent=" + agent + "&id=" + id,
			"/api/sessions/markdown?agent=" + agent + "&id=" + id,
			"/api/sessions/one?key=" + agent + ":" + id,
		} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("deleted recording visible at %s: %d %s", path, w.Code, w.Body)
			}
			if strings.HasPrefix(path, "/api/sessions?limit=") && strings.Contains(w.Body.String(), id) {
				t.Fatalf("deleted session listed at %s: %s", path, w.Body)
			}
		}
	}
	check("pi")
}

// Deleting one mapped client's session must not hide another client later
// mapped to the same Agent and session ID.
func TestMappingAnotherClientDoesNotHideItsSession(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const first, second, id = "deleted-client", "visible-client", "same-session"
	at := time.Now().Add(-2 * time.Hour)
	for i, client := range []string{first, second} {
		when := at.Add(-time.Duration(i) * time.Hour)
		usage.Append(usage.Record{Time: when, Agent: client, Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
		if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: id, Time: when,
			Input: []sessions.Part{{Role: "user", Kind: "text", Text: client + " question"}}}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{first: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	w := request("POST", "/api/sessions/delete", `{"agent":"pi","ids":["same-session"]}`)
	var result struct {
		Deleted []string `json:"deleted"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || len(result.Deleted) != 1 {
		t.Fatalf("delete first client: %d %s (%v)", w.Code, w.Body, err)
	}
	cfg = settings.Load()
	cfg.ClientAgents = map[string]string{first: "pi", second: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/sessions?limit=20", "/api/sessions/manage?agent=pi", "/api/sessions/search?agent=pi&q=visible-client", "/api/sessions/transcript?agent=pi&id=" + id, "/api/sessions/markdown?agent=pi&id=" + id} {
		w = request("GET", path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "visible-client") || strings.Contains(w.Body.String(), "deleted-client question") {
			t.Fatalf("visible second client at %s: %d %s", path, w.Code, w.Body)
		}
	}
	stats := combinedSessionStats(0).AllSessions()
	if len(stats) != 1 || stats[0].Input != 2 || stats[0].Title != second+" question" {
		t.Fatalf("stats should keep usage and use the visible title: %+v", stats)
	}
	firstTrash := sessions.Trash()
	if len(firstTrash) != 1 {
		t.Fatalf("first deletion trash: %+v", firstTrash)
	}
	w = request("POST", "/api/sessions/delete", `{"agent":"pi","ids":["same-session"]}`)
	result = struct {
		Deleted []string `json:"deleted"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || len(result.Deleted) != 1 {
		t.Fatalf("delete second client: %d %s (%v)", w.Code, w.Body, err)
	}
	trash := sessions.Trash()
	if len(trash) != 2 || trash[0].Key == firstTrash[0].Key {
		t.Fatalf("separate deletion entries: %+v", trash)
	}
	restore := func(key string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"key": key})
		if err != nil {
			t.Fatal(err)
		}
		w := request("POST", "/api/sessions/restore", string(body))
		if w.Code != http.StatusOK {
			t.Fatalf("restore %s: %d %s", key, w.Code, w.Body)
		}
	}
	restore(trash[0].Key)
	w = request("GET", "/api/sessions/transcript?agent=pi&id="+id, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "visible-client question") || strings.Contains(w.Body.String(), "deleted-client question") {
		t.Fatalf("restore second client only: %d %s", w.Code, w.Body)
	}
	restore(firstTrash[0].Key)
	w = request("GET", "/api/sessions/transcript?agent=pi&id="+id, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "visible-client question") || !strings.Contains(w.Body.String(), "deleted-client question") {
		t.Fatalf("restore both clients: %d %s", w.Code, w.Body)
	}
}
