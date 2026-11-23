package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestSessionsSameWithoutRows(t *testing.T) {
	h := sandboxHome(t)
	at1, _ := time.Parse(time.RFC3339, "2026-09-20T10:00:00Z")
	at2, _ := time.Parse(time.RFC3339, "2026-09-21T10:00:00Z")
	writePiSession(t, h, "00000001-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at1, 10, 2)
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	tag := ""
	poll := func(what string, wantSame bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/sessions", nil)
		r.Header.Set("X-Magpie-Had", tag)
		w := httptest.NewRecorder()
		rowed := listsRowed.Load()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body)
		}
		same, made := w.Header().Get("X-Magpie-Same") == "1", listsRowed.Load()-rowed
		if same != wantSame || wantSame && (made != 0 || w.Body.Len() != 0) || !wantSame && made != 1 {
			t.Fatalf("%s: same %v, rows made %d times, %d bytes; want same %v", what, same, made, w.Body.Len(), wantSame)
		}
		if got := w.Header().Get("X-Magpie-Tag"); got == "" || wantSame && got != tag {
			t.Fatalf("%s: tag %q, had %q", what, got, tag)
		}
		tag = w.Header().Get("X-Magpie-Tag")
	}
	poll("the first ask", false)
	for range 3 {
		poll("an unchanged poll", true)
	}

	usage.Append(usage.Record{Time: time.Now(), Agent: "opencode", Session: "gw-only", Provider: "fake", Model: "m", Status: 200})
	poll("after a gateway call", false)
	poll("the poll after it", true)

	if err := settings.EditUsageAliases(func(map[string]string) (map[string]string, error) {
		return map[string]string{"claude-sonnet-5": "sonnet"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	poll("after an alias", false)
	poll("the poll after it", true)

	p := writePiSession(t, h, "00000002-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at2, 10, 2)
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	poll("after a new session", false)
	poll("the poll after it", true)

	tag = "0123"
	poll("an ask with another tag", false)
}

func TestSessionsConditionalPollFollowsClientReassignment(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	const client, id = "review-bridge", "conditional-session"
	usage.Append(usage.Record{Time: time.Now(), Agent: client, Session: id, Provider: "fake", Model: "m", Input: 1, Status: http.StatusOK})
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	poll := func(tag string, wantSame bool, wantAgent string) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/sessions?limit=20", nil)
		r.Header.Set("X-Magpie-Had", tag)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusOK || (w.Header().Get("X-Magpie-Same") == "1") != wantSame {
			t.Fatalf("poll as %s: %d, same=%q, body=%s", wantAgent, w.Code, w.Header().Get("X-Magpie-Same"), w.Body)
		}
		if !wantSame {
			var result struct {
				Sessions []struct {
					Agent string `json:"agent"`
					ID    string `json:"id"`
				} `json:"sessions"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Sessions) != 1 || result.Sessions[0].Agent != wantAgent || result.Sessions[0].ID != id {
				t.Fatalf("poll as %s: %s (%v)", wantAgent, w.Body, err)
			}
		}
		if next := w.Header().Get("X-Magpie-Tag"); next != "" {
			return next
		}
		t.Fatal("poll returned no cache tag")
		return ""
	}
	tag := poll("", false, client)
	tag = poll(tag, true, client)
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{client: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	tag = poll(tag, false, "pi")
	tag = poll(tag, true, "pi")
	cfg = settings.Load()
	cfg.ClientAgents = nil
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	poll(tag, false, client)
}
