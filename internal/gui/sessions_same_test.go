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

func TestSessionsSentOnceWhileTheSame(t *testing.T) {
	h := sandboxHome(t)
	at1, _ := time.Parse(time.RFC3339, "2026-09-20T10:00:00Z")
	at2, _ := time.Parse(time.RFC3339, "2026-09-21T10:00:00Z")
	writePiSession(t, h, "00000001-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at1, 10, 2)
	sessions.Reset()
	forgetStats()
	t.Cleanup(func() { sessions.Reset(); forgetStats() })

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	get := func(path, had string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if had != "" {
			r.Header.Set("X-Magpie-Had", had)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w
	}
	for _, path := range []string{"/api/sessions", "/api/sessions/stats?days=0"} {
		first := get(path, "")
		tag := first.Header().Get("X-Magpie-Tag")
		if tag == "" || first.Body.Len() == 0 || first.Header().Get("X-Magpie-Same") != "" {
			t.Fatalf("%s: the first answer has tag %q and %d bytes, same %q", path, tag, first.Body.Len(), first.Header().Get("X-Magpie-Same"))
		}
		again := get(path, tag)
		if again.Header().Get("X-Magpie-Same") != "1" || again.Body.Len() != 0 || again.Header().Get("X-Magpie-Tag") != tag {
			t.Errorf("%s: asked with the answer's own tag, got same %q, %d bytes, tag %q", path, again.Header().Get("X-Magpie-Same"), again.Body.Len(), again.Header().Get("X-Magpie-Tag"))
		}
		if other := get(path, "0123"); other.Header().Get("X-Magpie-Same") != "" || other.Body.String() != first.Body.String() {
			t.Errorf("%s: asked with another tag, got same %q and %d bytes, want the whole answer", path, other.Header().Get("X-Magpie-Same"), other.Body.Len())
		}
	}

	tags := map[string]string{}
	bodies := map[string]string{}
	for _, path := range []string{"/api/sessions", "/api/sessions/stats?days=0"} {
		w := get(path, "")
		tags[path], bodies[path] = w.Header().Get("X-Magpie-Tag"), w.Body.String()
	}
	writePiSession(t, h, "00000002-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at2, 10, 2)
	sessions.Reset()
	forgetStats()
	for path, had := range tags {
		w := get(path, had)
		if w.Header().Get("X-Magpie-Same") != "" || w.Body.Len() == 0 || w.Header().Get("X-Magpie-Tag") == had {
			t.Errorf("%s: after a new session, asked with the old tag, got same %q, %d bytes, tag %q", path, w.Header().Get("X-Magpie-Same"), w.Body.Len(), w.Header().Get("X-Magpie-Tag"))
		}
		whole := get(path, "")
		if path != "/api/sessions" {
			if w.Body.String() != whole.Body.String() {
				t.Errorf("%s: asked with the old tag, got %s, want the whole answer", path, w.Body)
			}
			continue
		}
		if w.Header().Get("X-Magpie-Delta") != "sessions" {
			t.Fatalf("the list after a new session: delta %q, want sessions", w.Header().Get("X-Magpie-Delta"))
		}
		var delta, old, want struct {
			Sessions []json.RawMessage `json:"sessions"`
			Terminal bool              `json:"terminal"`
			Dirs     []string          `json:"dirs"`
		}
		for _, b := range []struct {
			s  string
			to any
		}{{w.Body.String(), &delta}, {bodies[path], &old}, {whole.Body.String(), &want}} {
			if err := json.Unmarshal([]byte(b.s), b.to); err != nil {
				t.Fatal(err)
			}
		}
		if len(delta.Sessions) != 2 || string(delta.Sessions[1]) != "[0,1]" || !strings.Contains(string(delta.Sessions[0]), "00000002") {
			t.Fatalf("the delta's list is %s, want the new row and [0,1]", w.Body)
		}
		var back []json.RawMessage
		for _, r := range delta.Sessions {
			var run []int
			if json.Unmarshal(r, &run) == nil {
				back = append(back, old.Sessions[run[0]:run[0]+run[1]]...)
				continue
			}
			back = append(back, r)
		}
		delta.Sessions = back
		got, _ := json.Marshal(delta)
		if wantB, _ := json.Marshal(want); string(got) != string(wantB) {
			t.Errorf("the delta read on the old list is %s, want %s", got, wantB)
		}
	}
}
