package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestTopSessionsMarkWhatOnlyTheGatewaySaw(t *testing.T) {
	h := sandboxHome(t)
	now := time.Now()
	writePiSession(t, h, "native", "/work", "claude-sonnet-5", "hello", "done", "", now.Add(-time.Hour), 10, 2)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	t.Cleanup(func() { statsMemo.Lock(); statsMemo.m = nil; statsMemo.Unlock() })
	statsMemo.Lock()
	statsMemo.m = nil
	statsMemo.Unlock()
	usage.Append(usage.Record{Time: now.Add(-time.Minute), Agent: "pi", Session: "0199f1c2-subagent", Requested: "deepseek/deepseek-v4-pro", Provider: "deepseek", Model: "deepseek-v4-pro", Input: 2000, Output: 300, CacheRead: 60000, Status: 200})

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/overview?days=7", nil))
	if w.Code != 200 {
		t.Fatalf("overview: %d %s", w.Code, w.Body)
	}
	var ov struct {
		Top map[string][]map[string]any `json:"top"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	seen := map[string]any{}
	for _, s := range ov.Top["tokens"] {
		seen[fmt.Sprint(s["agent"], ":", s["id"])] = s["gateway"]
	}
	if len(seen) != 2 {
		t.Fatalf("top sessions: %s", w.Body)
	}
	if g := seen["pi:0199f1c2-subagent"]; g != true {
		t.Errorf("the gateway-only Pi session isn't marked the gateway's (gateway=%v): %s", g, w.Body)
	}
	if g, ok := seen["pi:native"]; !ok || g != nil {
		t.Errorf("the native session is marked the gateway's (gateway=%v): %s", g, w.Body)
	}
}
