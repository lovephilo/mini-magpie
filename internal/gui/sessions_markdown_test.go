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
)

func TestSessionExportMarkdown(t *testing.T) {
	h := sandboxHome(t)
	if err := os.MkdirAll(filepath.Join(h, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	id := "0a1b2c3d-1111-2222-3333-444444444444"
	at, _ := time.Parse(time.RFC3339, "2026-09-20T10:00:00Z")
	writePiSession(t, h, id, "/work", "claude-sonnet-5", "Rename foo to bar", "Renamed it in a.go.", "", at, 10, 2)
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	q := "?agent=pi&id=" + id
	check := func(md string) {
		t.Helper()
		for _, want := range []string{"# Rename foo to bar\n", "- **Agent:** Pi\n", "- **Folder:** /work\n", "## User\n\nRename foo to bar\n", "## Assistant\n\nRenamed it in a.go.\n"} {
			if !strings.Contains(md, want) {
				t.Fatalf("no %q in\n%s", want, md)
			}
		}
	}
	for _, want := range []string{"magpie-session-pi-0a1b2c3d-111.md", "magpie-session-pi-0a1b2c3d-111-2.md"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/export"+q, strings.NewReader("{}")))
		var out struct{ Path string }
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 200 || filepath.Base(out.Path) != want {
			t.Fatalf("export: %d %s, want %s", w.Code, w.Body, want)
		}
		b, err := os.ReadFile(filepath.Join(h, "Downloads", want))
		if err != nil {
			t.Fatal(err)
		}
		check(string(b))
	}

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/markdown"+q, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), `filename="magpie-session-pi-0a1b2c3d-111.md"`) {
		t.Fatalf("download: %d %v", w.Code, w.Header())
	}
	check(w.Body.String())

	for _, bad := range []string{"?agent=pi&id=nope", "?agent=pi&id=../../etc/passwd"} {
		for _, r := range []*http.Request{httptest.NewRequest("GET", "/api/sessions/markdown"+bad, nil), httptest.NewRequest("POST", "/api/sessions/export"+bad, strings.NewReader("{}"))} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code == 200 {
				t.Fatalf("%s %s: %d %s", r.Method, bad, w.Code, w.Body)
			}
		}
	}
}

func TestEmptySessionOpens(t *testing.T) {
	h := sandboxHome(t)
	const id = "01a12261-d5bb-7f03-a40e-c4adca978a90"
	at, _ := time.Parse(time.RFC3339, "2026-10-10T04:36:39Z")
	writePiSession(t, h, id, "/work", "", "", "", "", at, 0, 0)
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if w := get("/api/sessions/manage?agent=pi"); !strings.Contains(w.Body.String(), id) {
		t.Fatalf("not listed: %s", w.Body)
	}
	if w := get("/api/sessions/transcript?agent=pi&id=" + id); w.Code != 200 || strings.Contains(w.Body.String(), "no such session") {
		t.Fatalf("conversation: %d %s", w.Code, w.Body)
	}
	if w := get("/api/sessions/markdown?agent=pi&id=" + id); w.Code != 200 {
		t.Fatalf("markdown: %d %s", w.Code, w.Body)
	}
}
