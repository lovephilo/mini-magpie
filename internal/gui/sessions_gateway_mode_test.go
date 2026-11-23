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
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestGatewayModeListsNoOwnSessions(t *testing.T) {
	h := sandboxHome(t)
	if err := os.MkdirAll(filepath.Join(h, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	const local, trashed = "11111111-1111-2222-3333-444444444444", "22222222-1111-2222-3333-444444444444"
	localFile := writePiSession(t, h, local, "/work", "claude-sonnet-5", "my local secret plan", "done", "", at, 10, 2)
	writePiSession(t, h, trashed, "/work", "claude-sonnet-5", "an old local plan", "done", "", at.Add(-time.Minute), 10, 2)
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	gatewayModeRoutes(mux)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	ok := func(method, path, body string) string {
		t.Helper()
		code, b := call(method, path, body)
		if code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, code, b)
		}
		return b
	}

	ok("POST", "/api/sessions/recording", `{"on":true}`)
	const remote = "ses_remote_pi_1"
	usage.Append(usage.Record{Time: at, Agent: "pi", Session: remote, Provider: "fake", Model: "m", Input: 50, Output: 5, Status: 200})
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: "pi", Session: remote, Time: at,
		Input:  []sessions.Part{{Role: "user", Kind: "text", Text: "rename foo to bar remotely"}},
		Output: []sessions.Part{{Role: "assistant", Kind: "text", Text: "Renamed it."}}}); err != nil {
		t.Fatal(err)
	}

	listed := func() map[string]bool {
		t.Helper()
		var out struct{ Sessions []sessions.Session }
		if err := json.Unmarshal([]byte(ok("GET", "/api/sessions", "")), &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, s := range out.Sessions {
			m[s.Agent+":"+s.ID] = true
		}
		return m
	}

	if _, err := sessions.Delete("pi", trashed); err != nil {
		t.Fatal(err)
	}
	if l := listed(); !l["pi:"+local] || !l["pi:"+remote] {
		t.Fatalf("gateway mode off: listed %v", l)
	}
	ok("GET", "/api/sessions/one?key=pi:"+local, "")
	if b := ok("GET", "/api/sessions/transcript?agent=pi&id="+local, ""); !strings.Contains(b, "secret plan") {
		t.Fatalf("gateway mode off: the local transcript: %s", b)
	}
	var trash struct {
		Trash []struct {
			Key string `json:"key"`
			ID  string `json:"id"`
		} `json:"trash"`
	}
	json.Unmarshal([]byte(ok("GET", "/api/sessions/manage?agent=pi", "")), &trash)
	trashKey := ""
	for _, tr := range trash.Trash {
		if tr.ID == trashed {
			trashKey = tr.Key
		}
	}
	if trashKey == "" {
		t.Fatalf("gateway mode off: the trash has no %s: %+v", trashed, trash)
	}

	webPage.Store(true)
	t.Cleanup(func() {
		webPage.Store(false)
		ownWas.Store(0)
		sessions.Reset()
		forgetStats()
	})
	ok("POST", "/api/settings/gateway-mode", `{"mode":"on"}`)
	if settings.Load().GatewayMode != "on" {
		t.Fatal("gateway mode wasn't saved")
	}
	ownLeft := func(what, body string) {
		t.Helper()
		for _, s := range []string{local, trashed, "secret plan", "old local plan", "/work"} {
			if strings.Contains(body, s) {
				t.Fatalf("gateway mode: %s says %q:\n%s", what, s, body)
			}
		}
	}
	if l := listed(); len(l) != 1 || !l["pi:"+remote] {
		t.Fatalf("gateway mode: listed %v, want the gateway's session alone", l)
	}
	b := ok("GET", "/api/sessions", "")
	ownLeft("the list", b)
	for _, days := range []string{"0", "7"} {
		ownLeft("stats", ok("GET", "/api/sessions/stats?days="+days, ""))
		b = ok("GET", "/api/sessions/overview?days="+days, "")
		ownLeft("the overview", b)
		if !strings.Contains(b, remote) {
			t.Fatalf("gateway mode: the overview leaves out the gateway's session: %s", b)
		}
	}
	if code, b := call("GET", "/api/sessions/one?key=pi:"+local, ""); code == 200 {
		t.Fatalf("gateway mode: one local: %d %s", code, b)
	}
	ok("GET", "/api/sessions/one?key=pi:"+remote, "")
	for _, p := range []string{"GET /api/sessions/transcript", "GET /api/sessions/markdown", "POST /api/sessions/export"} {
		method, path, _ := strings.Cut(p, " ")
		if code, b := call(method, path+"?agent=pi&id="+local, "{}"); code == 200 || strings.Contains(b, "secret") {
			t.Fatalf("gateway mode: %s: %d %s", p, code, b)
		}
	}
	if b := ok("GET", "/api/sessions/transcript?agent=pi&id="+remote, ""); !strings.Contains(b, "rename foo") {
		t.Fatalf("gateway mode: the gateway's transcript: %s", b)
	}
	if b := ok("GET", "/api/sessions/markdown?agent=pi&id="+remote, ""); !strings.Contains(b, "rename foo") {
		t.Fatalf("gateway mode: the gateway's Markdown: %s", b)
	}
	ownLeft("search", ok("GET", "/api/sessions/search?agent=pi&q=secret", ""))
	ownLeft("every agent's search", ok("GET", "/api/sessions/said?q=secret", ""))
	if b := ok("GET", "/api/sessions/search?agent=pi&q=remotely", ""); !strings.Contains(b, remote) {
		t.Fatalf("gateway mode: search leaves out the gateway's session: %s", b)
	}
	for _, agent := range []string{"", "pi"} {
		b = ok("GET", "/api/sessions/manage?agent="+agent, "")
		ownLeft("manage", b)
		var m struct {
			Agents []struct{ Agent string }
			Reads  readsJSON
		}
		json.Unmarshal([]byte(b), &m)
		if len(m.Agents) != 1 || m.Agents[0].Agent != "pi" || !m.Reads.Gateway || len(m.Reads.Found) != 0 {
			t.Fatalf("gateway mode: manage = %s", b)
		}
	}
	if b := ok("GET", "/api/sessions/reads", ""); !strings.Contains(b, `"gateway":true`) {
		t.Fatalf("gateway mode: reads = %s", b)
	}
	b = ok("POST", "/api/sessions/delete", `{"agent":"pi","ids":["`+local+`"]}`)
	if _, err := os.Stat(localFile); err != nil || !strings.Contains(b, `"refused":[{`) {
		t.Fatalf("gateway mode: delete of a local session: %s (%v)", b, err)
	}
	if code, b := call("POST", "/api/sessions/restore", `{"key":"`+trashKey+`"}`); code == 200 {
		t.Fatalf("gateway mode: restore of a local session: %s", b)
	}
	for _, body := range []string{`{"keys":["` + trashKey + `"]}`, `{"all":true}`} {
		if b := ok("POST", "/api/sessions/purge", body); !strings.Contains(b, `"purged":[]`) {
			t.Fatalf("gateway mode: purge of a local session: %s", b)
		}
	}

	ok("POST", "/api/settings/gateway-mode", `{"mode":"off"}`)
	if l := listed(); !l["pi:"+local] || !l["pi:"+remote] {
		t.Fatalf("gateway mode turned off: listed %v", l)
	}
	if b := ok("GET", "/api/sessions/manage?agent=pi", ""); !strings.Contains(b, trashed) {
		t.Fatalf("gateway mode turned off: the trash lost the local session: %s", b)
	}
}
