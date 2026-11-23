package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestSessionsManageCarriesUsage(t *testing.T) {
	h := sandboxHome(t)
	pi := filepath.Join(h, ".pi", "agent")
	copyTree(t, filepath.Join("..", "sessions", "testdata", "pi"), pi)
	t.Setenv("PI_CODING_AGENT_DIR", pi)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	const id = "0199aaaa-1111-7222-8333-444455556666"
	usage.Append(usage.Record{Time: time.Now(), Agent: "pi", Session: id, Provider: "relay", Model: "opus-x", Effort: "high", Input: 30, Output: 5, Status: 200})

	mux := http.NewServeMux()
	sessionManageRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/manage?agent=pi", nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out struct {
		Sessions []struct {
			ID     string `json:"id"`
			Input  int    `json:"input"`
			Output int    `json:"output"`
			Models []struct {
				Model string `json:"model"`
			} `json:"models"`
			Via []usage.Via `json:"via"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, s := range out.Sessions {
		if s.ID != id {
			continue
		}
		if s.Input == 0 || s.Output == 0 || len(s.Models) == 0 || s.Models[0].Model == "" {
			t.Fatalf("no usage on the session: %+v", s)
		}
		if len(s.Via) != 1 || s.Via[0].Provider != "relay" || s.Via[0].Model != "opus-x" || s.Via[0].Effort != "high" || s.Via[0].Calls != 1 {
			t.Fatalf("via %+v", s.Via)
		}
		return
	}
	t.Fatalf("session %s not listed: %s", id, w.Body)
}
