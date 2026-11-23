package agent

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// A plugin's declared User-Agent can overlap an older gateway signature.
// Its requests, usage and recordings must stay with the plugin's identity.
func TestPluginClientIdentityThroughGateway(t *testing.T) {
	pluggedHome(t, `
export const agent = { id: "review-agent", config: "~/.review-agent.json", ua: ["cursor-fixture"] };
export function connect() { return { enabled: true }; }
`)
	t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
	if err := os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog.CachePath(), []byte(`{"fixture":{"id":"fixture","models":{"m":{"id":"m","cost":{"input":1,"output":1}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	sessions.Reset()
	t.Cleanup(func() { sessions.Reset(); catalog.Reset() })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"reply","object":"chat.completion","model":"m","choices":[{"message":{"role":"assistant","content":"recorded answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`))
	}))
	t.Cleanup(upstream.Close)
	if err := provider.Save(provider.Provider{ID: "fixture", Name: "Fixture", Key: "k", Chat: upstream.URL, Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "plugin-client-session"
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"fixture/m","messages":[{"role":"user","content":"hello plugin"}]}`))
	req.Header.Set("Authorization", "Bearer "+gateway.Token)
	req.Header.Set("User-Agent", "cursor-fixture/1.0")
	req.Header.Set(gateway.SessionHeader, id)
	w := httptest.NewRecorder()
	gateway.New().Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("gateway: %d %s", w.Code, w.Body)
	}
	g, ok := usage.GatewaySessionByID("review-agent", id, nil)
	if !ok || g.Agent != "review-agent" || g.Input != 3 || g.Output != 2 {
		t.Fatalf("plugin session: %+v, found %v", g, ok)
	}
	if _, ok := usage.GatewaySessionByID("cursor-local", id, nil); ok {
		t.Fatal("request was attributed to the old gateway client")
	}
	tr, err := sessions.GatewayTranscript("review-agent", id)
	if err != nil || tr.Captured != 1 || len(tr.Parts) != 2 || tr.Parts[0].Text != "hello plugin" {
		t.Fatalf("plugin recording: %+v, %v", tr, err)
	}
}
