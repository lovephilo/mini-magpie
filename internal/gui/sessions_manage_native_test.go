package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestManageCountsAGatewaySessionTheAgentKeepsOnce(t *testing.T) {
	h := sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	const id = "3c9e1f2a-5b6d-4e7f-8a9b-0c1d2e3f4a5b"
	at, _ := time.Parse(time.RFC3339, "2026-09-19T08:00:00Z")
	// an empty Pi session file with only the header (nothing said)
	writePiSession(t, h, id, "/work/app", "", "", "", "", at, 0, 0)
	usage.Append(usage.Record{Time: time.Now().Add(-2 * time.Hour), Agent: "pi", Session: id, Provider: "deepseek", Model: "deepseek-flash", Input: 40, Output: 9, Status: 200})
	mux := http.NewServeMux()
	sessionManageRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/manage?agent=pi", nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var m struct {
		Agents []struct {
			Agent string `json:"agent"`
			Count int    `json:"count"`
		} `json:"agents"`
		Agent    string `json:"agent"`
		Sessions []struct {
			ID      string `json:"id"`
			Gateway bool   `json:"gateway"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Agent != "pi" || len(m.Sessions) != 1 || m.Sessions[0].ID != id || m.Sessions[0].Gateway {
		t.Fatalf("listed %q: %+v", m.Agent, m.Sessions)
	}
	if len(m.Agents) != 1 || m.Agents[0].Count != 1 {
		t.Fatalf("one session listed, counted %+v", m.Agents)
	}
}
