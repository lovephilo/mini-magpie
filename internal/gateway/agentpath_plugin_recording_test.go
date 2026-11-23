package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// A legacy explicit client path may now name an installed plugin's alias.
// Its usage and recording must use the same identity at request time.
func TestAgentPathPluginAliasKeepsRecordedConversation(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	was := usage.PluginAgents
	usage.PluginAgents = func() []usage.Known {
		return []usage.Known{{ID: "review-agent", Names: []string{"review-agent", "openbot"}}}
	}
	t.Cleanup(func() { usage.PluginAgents = was })
	serveOn(t, "fake", "k", []string{"m1"}, archiveVendor{})
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:3425/agent/openbot/v1/chat/completions", strings.NewReader(`{"model":"fake/m1","messages":[{"role":"user","content":"path question"}]}`))
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set(SessionHeader, "plugin-path-history")
	w := httptest.NewRecorder()
	lanGuard(New().Handler()).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("gateway: %d %s", w.Code, w.Body)
	}
	g, ok := usage.GatewaySessionByID("review-agent", "plugin-path-history", nil)
	if !ok {
		t.Fatal("the plugin's gateway session was not listed")
	}
	tr, err := sessions.GatewayTranscriptOf(g.RecordingAgents(), g.ID)
	if err != nil || tr.Captured != 1 || len(tr.Parts) != 2 || tr.Parts[0].Text != "path question" {
		t.Fatalf("gateway session lost its recording: sources=%v transcript=%+v err=%v", g.RecordingAgents(), tr, err)
	}
}
