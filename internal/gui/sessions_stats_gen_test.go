package gui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestStatsTagKeptWhileTheSame(t *testing.T) {
	h := sandboxHome(t)
	at1, _ := time.Parse(time.RFC3339, "2026-09-20T10:00:00Z")
	at2, _ := time.Parse(time.RFC3339, "2026-09-21T10:00:00Z")
	writePiSession(t, h, "00000001-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at1, 10, 2)
	sessions.Reset()
	forgetStats()
	t.Cleanup(func() { sessions.Reset(); forgetStats() })

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	get := func(had string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/sessions/stats?days=0", nil)
		if had != "" {
			r.Header.Set("X-Magpie-Had", had)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return w
	}
	kept := func() (uint64, bool) {
		statsMemo.Lock()
		defer statsMemo.Unlock()
		k := statsMemo.m[0]
		return k.gen, k.busy
	}
	age := func() {
		statsMemo.Lock()
		statsMemo.m[0].at = time.Now().Add(-time.Minute)
		statsMemo.Unlock()
	}
	settled := func() uint64 {
		for range 500 {
			if gen, busy := kept(); !busy {
				return gen
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the read behind never ended")
		return 0
	}

	first := get("")
	tag := first.Header().Get("X-Magpie-Tag")
	gen := settled()
	age()
	if w := get(tag); w.Header().Get("X-Magpie-Same") != "1" {
		t.Fatalf("asked with its own tag: same %q", w.Header().Get("X-Magpie-Same"))
	}
	if got := settled(); got != gen {
		t.Errorf("read again behind with nothing changed, gen %d, want %d kept", got, gen)
	}
	if w := get(tag); w.Header().Get("X-Magpie-Same") != "1" || w.Header().Get("X-Magpie-Tag") != tag {
		t.Errorf("after the read behind, asked with its own tag: same %q, tag %q", w.Header().Get("X-Magpie-Same"), w.Header().Get("X-Magpie-Tag"))
	}

	writePiSession(t, h, "00000002-1111-2222-3333-444444444444", "/work", "claude-sonnet-5", "hi", "done", "", at2, 10, 2)
	sessions.Reset()
	age()
	get(tag)
	if got := settled(); got == gen {
		t.Fatalf("a new session read behind kept gen %d", got)
	}
	w := get(tag)
	if w.Header().Get("X-Magpie-Same") != "" || w.Body.Len() == 0 || w.Header().Get("X-Magpie-Tag") == tag {
		t.Errorf("after the stats changed, asked with the old tag: same %q, %d bytes, tag %q", w.Header().Get("X-Magpie-Same"), w.Body.Len(), w.Header().Get("X-Magpie-Tag"))
	}
}
