package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestSessionTabCountsAreTheirRows(t *testing.T) {
	home := sandboxHome(t)
	pi := filepath.Join(home, ".pi", "agent")
	copyTree(t, filepath.Join("..", "sessions", "testdata", "pi-subagents"), pi)
	const scout = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"
	old := time.Now().Add(-2 * time.Hour)
	filepath.WalkDir(pi, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			err = os.Chtimes(p, old, old)
		}
		return err
	})
	at := old.UTC()

	if err := os.MkdirAll(filepath.Dir(usage.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(usage.Path())
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	enc.Encode(usage.Record{Time: at, Agent: "pi", Provider: "fake", Model: "m", Session: scout, Input: 10, Status: 200})
	enc.Encode(usage.Record{Time: at, Agent: "pi", Provider: "fake", Model: "m", Session: "elsewhere", Input: 10, Status: 200})
	f.Close()
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	type view struct {
		Agent  string `json:"agent"`
		Agents []struct {
			Agent string `json:"agent"`
			Count int    `json:"count"`
		} `json:"agents"`
		Sessions []sessions.Managed `json:"sessions"`
	}
	get := func(agent string) view {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/manage?agent="+agent, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", agent, w.Code, w.Body)
		}
		var v view
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if v.Agent != agent {
			t.Fatalf("asked for %s, shown %s", agent, v.Agent)
		}
		return v
	}
	v := get("pi")
	var ids []string
	for _, s := range v.Sessions {
		ids = append(ids, s.ID)
		if s.ID == scout {
			t.Errorf("pi lists the scout's calls as a row of their own")
		}
	}
	if len(v.Sessions) != 2 {
		t.Errorf("pi lists %v, want 2 rows", ids)
	}
	for _, a := range v.Agents {
		if a.Agent == "pi" && a.Count != 2 {
			t.Errorf("the pi tab says %d, its list 2", a.Count)
		}
	}
	body, _ := json.Marshal(map[string]any{"agent": "pi", "ids": ids})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/delete", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	var out struct {
		Deleted []string          `json:"deleted"`
		Refused []json.RawMessage `json:"refused"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Refused) != 0 || len(out.Deleted) != len(ids) {
		t.Errorf("deleting the Pi rows %v: %s", ids, w.Body)
	}
}
