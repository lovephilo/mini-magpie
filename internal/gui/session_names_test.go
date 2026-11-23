package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestSessionTitlesNameOtherAgents(t *testing.T) {
	h := sandboxHome(t)
	t.Cleanup(sessions.Reset)
	sessions.Reset()
	const id = "578bd3d1-834b-43fb-b40c-ed9d17ad7731"
	at, _ := time.Parse(time.RFC3339, "2026-10-08T10:00:01Z")
	writePiSession(t, h, id, "/work/app", "claude-opus-5-5", "把路由页的会话名显示出来", "好", "路由会话名", at, 10, 5)
	mux := http.NewServeMux()
	traceRoutes(mux)
	body := `{"ids":[],"routeIds":[],"sessions":["pi:` + id + `","pi:00000000-0000-0000-0000-000000000000","claude:` + id + `"]}`
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/gateway/session-titles", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out struct {
		Titles map[string]string `json:"titles"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"pi:" + id: "路由会话名"}
	if len(out.Titles) != len(want) || out.Titles["pi:"+id] != want["pi:"+id] {
		t.Fatalf("titles = %v, want %v (body %s)", out.Titles, want, w.Body)
	}
}

func TestSessionTitlesFallBackToFirstPrompt(t *testing.T) {
	h := sandboxHome(t)
	t.Cleanup(sessions.Reset)
	sessions.Reset()
	const unnamed, named = "019b0001-aaaa-7bbb-8ccc-000000000001", "019b0001-aaaa-7bbb-8ccc-000000000002"
	at, _ := time.Parse(time.RFC3339, "2026-11-04T10:00:00Z")
	writePiSession(t, h, unnamed, "/work/app", "claude-opus-5-5", "把路由页的会话名\n显示出来", "好", "", at, 10, 5)
	writePiSession(t, h, named, "/work/app", "claude-opus-5-5", "把路由页的会话名\n显示出来", "好", "路由会话名", at.Add(time.Minute), 10, 5)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: "pi", Session: "ses_remote", Time: time.Now().UTC(),
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: "Deploy the staging server"}}}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	traceRoutes(mux)
	ask := func(body string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/gateway/session-titles", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	var others struct {
		Titles map[string]string `json:"titles"`
	}
	ask(`{"ids":[],"routeIds":[],"sessions":["pi:`+unnamed+`","pi:`+named+`","pi:ses_remote","pi:ses_none","claude:ses_remote"]}`, &others)
	if !strings.HasPrefix(others.Titles["pi:"+unnamed], "把路由页的会话名") || others.Titles["pi:"+named] != "路由会话名" || others.Titles["pi:ses_remote"] != "Deploy the staging server" || len(others.Titles) != 3 {
		t.Fatalf("titles = %q", others.Titles)
	}
}
