package gui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestOverviewSummedOncePerStats(t *testing.T) {
	h := sandboxHome(t)
	write := func(id string, out int) {
		writePiSession(t, h, id, "/work", "claude-sonnet-5", "hello", "done", "", time.Now().Add(-time.Hour), 10, out)
	}
	forget := func() {
		sessions.Reset()
		statsMemo.Lock()
		statsMemo.m = nil
		statsMemo.Unlock()
	}
	write("one", 2)
	forget()
	t.Cleanup(forget)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	ask := func(q string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/overview?"+q, nil))
		if w.Code != 200 {
			t.Fatalf("overview: %d %s", w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	made := overviewsMade.Load()
	first := ask("days=7")
	if again := ask("days=7"); !bytes.Equal(first, again) {
		t.Fatalf("the same stats answered differently:\n%s\n%s", first, again)
	}
	if n := overviewsMade.Load() - made; n != 1 {
		t.Fatalf("two asks of the same stats summed %d times, want 1", n)
	}
	ask("days=7&agent=codex")
	if n := overviewsMade.Load() - made; n != 2 {
		t.Fatalf("another filter summed %d times in all, want 2", n)
	}
	write("two", 5)
	forget()
	if next := ask("days=7"); bytes.Equal(first, next) {
		t.Fatalf("new stats answered with the old overview: %s", next)
	}
	if n := overviewsMade.Load() - made; n != 3 {
		t.Fatalf("new stats summed %d times in all, want 3", n)
	}
}
