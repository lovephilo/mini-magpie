package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestSessionReadsRoutes(t *testing.T) {
	h := sandboxHome(t)
	at, _ := time.Parse(time.RFC3339, "2026-09-20T10:00:00Z")
	writePiSession(t, h, "sess1", "/work/app", "claude-sonnet-5", "my secret plan", "ok", "", at, 10, 2)
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionManageRoutes(mux, folderOnly{})
	call := func(method, path, body string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	var r readsJSON
	json.Unmarshal(call("GET", "/api/sessions/reads", ""), &r)
	if r.Asked || r.All || len(r.Found) != 1 || r.Found[0].Agent != "pi" || r.Found[0].On {
		t.Fatalf("fresh reads = %+v, want pi found and off", r)
	}
	type manage struct {
		Sessions []struct {
			ID string `json:"id"`
		} `json:"sessions"`
		Reads readsJSON `json:"reads"`
	}
	var m manage
	json.Unmarshal(call("GET", "/api/sessions/manage", ""), &m)
	if len(m.Sessions) != 0 || m.Reads.Asked || len(m.Reads.Found) != 1 {
		t.Fatalf("not asked: manage = %+v", m)
	}
	if strings.Contains(string(call("GET", "/api/sessions/manage", "")), "secret") {
		t.Fatal("manage carries the session's text before it was allowed")
	}

	json.Unmarshal(call("POST", "/api/sessions/reads", `{"all":false,"agents":{"pi":true}}`), &r)
	if !r.Asked || r.All || !r.Found[0].On {
		t.Fatalf("after allow selected: %+v", r)
	}
	m = manage{}
	json.Unmarshal(call("GET", "/api/sessions/manage", ""), &m)
	if len(m.Sessions) != 1 || m.Sessions[0].ID != "sess1" {
		t.Fatalf("pi allowed: manage = %+v", m)
	}

	json.Unmarshal(call("POST", "/api/sessions/reads", `{"agents":{"pi":false}}`), &r)
	m = manage{}
	json.Unmarshal(call("GET", "/api/sessions/manage", ""), &m)
	if len(m.Sessions) != 0 || !m.Reads.Asked || m.Reads.Found[0].On {
		t.Fatalf("pi turned off: manage = %+v", m)
	}

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/reads", strings.NewReader("{")))
	if w.Code == 200 {
		t.Fatal("a body that isn't JSON was taken")
	}
}

func TestSessionReadsNewAgent(t *testing.T) {
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "allow", false: "keep off"}[allow], func(t *testing.T) {
			h := sandboxHome(t)
			copyTree(t, "../sessions/testdata/pi", filepath.Join(h, ".pi", "agent"))
			if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
				return &settings.SessionReads{Asked: true, Agents: map[string]bool{"other": true}}
			}); err != nil {
				t.Fatal(err)
			}
			sessions.Reset()
			t.Cleanup(sessions.Reset)
			mux := http.NewServeMux()
			sessionManageRoutes(mux, folderOnly{})
			call := func(method, path, body string) []byte {
				t.Helper()
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				if w.Code != 200 {
					t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
				}
				return w.Body.Bytes()
			}
			of := func(r readsJSON, agent string) readAgentJSON {
				t.Helper()
				for _, f := range r.Found {
					if f.Agent == agent {
						return f
					}
				}
				t.Fatalf("%s not found: %+v", agent, r.Found)
				return readAgentJSON{}
			}
			listed := func() []string {
				t.Helper()
				var m struct {
					Sessions []struct {
						ID    string `json:"id"`
						Agent string `json:"agent"`
					} `json:"sessions"`
				}
				json.Unmarshal(call("GET", "/api/sessions/manage?agent=pi", ""), &m)
				var ids []string
				for _, s := range m.Sessions {
					if s.Agent == "pi" {
						ids = append(ids, s.ID)
					}
				}
				return ids
			}
			var r readsJSON
			json.Unmarshal(call("GET", "/api/sessions/reads", ""), &r)
			if a := of(r, "pi"); a.On || !a.New {
				t.Fatalf("pi found after allow selected = %+v, want off and new", a)
			}
			if ids := listed(); len(ids) != 0 {
				t.Fatalf("pi listed before it was allowed: %v", ids)
			}
			body := `{"agents":{"pi":false}}`
			if allow {
				body = `{"agents":{"pi":true}}`
			}
			r = readsJSON{}
			json.Unmarshal(call("POST", "/api/sessions/reads", body), &r)
			a := of(r, "pi")
			if a.New || a.On != allow {
				t.Fatalf("after the answer: %+v", a)
			}
			if s := settings.Shared().SessionReads; s == nil || s.All || !s.Agents["other"] {
				t.Fatalf("the answer changed the rest of the choice: %+v", s)
			}
			ids := listed()
			if allow && len(ids) == 0 {
				t.Fatalf("pi allowed: listed %v", ids)
			}
			if !allow && len(ids) != 0 {
				t.Fatalf("pi kept off: listed %v", ids)
			}
		})
	}
}

func TestSessionReadsNewOnlyWhenNamed(t *testing.T) {
	for name, r := range map[string]*settings.SessionReads{
		"not asked":      {},
		"allow all":      {Asked: true, All: true},
		"all, other off": {Asked: true, All: true, Agents: map[string]bool{"other": false}},
	} {
		t.Run(name, func(t *testing.T) {
			h := sandboxHome(t)
			copyTree(t, "../sessions/testdata/pi", filepath.Join(h, ".pi", "agent"))
			if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads { return r }); err != nil {
				t.Fatal(err)
			}
			for _, f := range readsNow().Found {
				if f.New {
					t.Fatalf("%s new under %+v", f.Agent, r)
				}
			}
		})
	}
}
