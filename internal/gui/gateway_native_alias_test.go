package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// A client counted under Pi resolves to the same native conversation as the
// Pi row, including when the caller still holds the client's earlier name.
func TestMappedClientPrefersNativePiTranscriptAndExport(t *testing.T) {
	home := sandboxHome(t)
	const client, id = "mapped-bridge", "00000001-1111-2222-3333-444444444444"
	at := time.Now().Add(-time.Hour)
	writePiSession(t, home, id, "/work", "test-model", "native question", "native answer", "", at, 10, 2)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	usage.Append(usage.Record{Time: at, Agent: client, Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: id, Time: at,
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: "gateway question"}}}); err != nil {
		t.Fatal(err)
	}
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{client: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	for _, agent := range []string{client, "pi"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/transcript?agent="+agent+"&id="+id, nil))
		var tr sessions.Transcript
		if err := json.Unmarshal(w.Body.Bytes(), &tr); err != nil || w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "native question") || strings.Contains(w.Body.String(), "gateway question") {
			t.Fatalf("transcript as %s: %d %s (%v)", agent, w.Code, w.Body, err)
		}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/markdown?agent="+agent+"&id="+id, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "native question") || strings.Contains(w.Body.String(), "gateway question") {
			t.Fatalf("markdown as %s: %d %s", agent, w.Code, w.Body)
		}
	}
	cfg = settings.Load()
	cfg.ClientAgents = nil
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/transcript?agent="+client+"&id="+id, nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "gateway question") || strings.Contains(w.Body.String(), "native question") {
		t.Fatalf("unmapped client: %d %s", w.Code, w.Body)
	}
}
