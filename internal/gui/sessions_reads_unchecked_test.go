package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestSessionReadsUncheckedAgentAskedAgain(t *testing.T) {
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "count", false: "keep off"}[allow], func(t *testing.T) {
			h := sandboxHome(t)
			copyTree(t, "../sessions/testdata/pi", filepath.Join(h, ".pi", "agent"))
			if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads { return &settings.SessionReads{} }); err != nil {
				t.Fatal(err)
			}
			sessions.Reset()
			t.Cleanup(sessions.Reset)
			mux := http.NewServeMux()
			sessionManageRoutes(mux, folderOnly{})
			usageRoutes(mux, folderOnly{})
			call := func(method, path, body string) []byte {
				t.Helper()
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				if w.Code != 200 {
					t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
				}
				return w.Body.Bytes()
			}
			app := func(r readsJSON) readAgentJSON {
				t.Helper()
				for _, f := range r.Found {
					if f.Agent == "pi" {
						return f
					}
				}
				t.Fatalf("pi not found: %+v", r.Found)
				return readAgentJSON{}
			}
			appRows := func() int {
				t.Helper()
				var page ledgerJSON
				if err := json.Unmarshal(call("GET", "/api/usage/requests?period=all", ""), &page); err != nil {
					t.Fatal(err)
				}
				n := 0
				for _, row := range page.Rows {
					if row.Agent == "pi" {
						n++
					}
				}
				return n
			}
			var r readsJSON
			json.Unmarshal(call("POST", "/api/sessions/reads", `{"all":false,"agents":{"other":true,"pi":false}}`), &r)
			if a := app(r); a.On || !a.New {
				t.Fatalf("pi left off in the first choice = %+v, want off and asked about again", a)
			}
			if n := appRows(); n != 0 {
				t.Fatalf("%d of pi's calls counted before it was allowed", n)
			}
			body := `{"agents":{"pi":false}}`
			if allow {
				body = `{"agents":{"pi":true}}`
			}
			r = readsJSON{}
			json.Unmarshal(call("POST", "/api/sessions/reads", body), &r)
			if a := app(r); a.New || a.On != allow {
				t.Fatalf("after the answer: %+v", a)
			}
			if s := settings.Shared().SessionReads; s == nil || s.All || !s.Agents["other"] {
				t.Fatalf("the answer changed the rest of the choice: %+v", s)
			}
			if n := appRows(); allow && n == 0 || !allow && n != 0 {
				t.Fatalf("allowed %v: %d of pi's calls in Usage › Requests", allow, n)
			}
			r = readsJSON{}
			json.Unmarshal(call("GET", "/api/sessions/reads", ""), &r)
			if a := app(r); a.New {
				t.Fatalf("asked about again after the answer: %+v", a)
			}
		})
	}
}

func TestSessionReadsTurnedOffNotAskedAgain(t *testing.T) {
	for _, all := range []bool{true, false} {
		h := sandboxHome(t)
		copyTree(t, "../sessions/testdata/pi", filepath.Join(h, ".pi", "agent"))
		if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads { return &settings.SessionReads{} }); err != nil {
			t.Fatal(err)
		}
		on := true
		if err := sessions.SetReads(&all, map[string]bool{"pi": on}); err != nil {
			t.Fatal(err)
		}
		if err := sessions.SetReads(nil, map[string]bool{"pi": false}); err != nil {
			t.Fatal(err)
		}
		for _, f := range readsNow().Found {
			if f.Agent == "pi" && (f.On || f.New) {
				t.Fatalf("all %v, turned off in Settings: %+v", all, f)
			}
		}
	}
}
