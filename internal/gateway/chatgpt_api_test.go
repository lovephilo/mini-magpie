package gateway

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestLegacyChatGPTAPIAccountAndStoredEndpoint(t *testing.T) {
	const oldID = "chatgpt-api"
	fresh(t)

	dir := filepath.Dir(provider.Path())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "logins.json")
	stored := mustJSON([]map[string]any{{
		"agent": oldID, "user": "me@example.com", "plan": "plus", "on": true,
		"auth": map[string]any{
			"clientId": "oaiapp_1", "hostId": "urn:uuid:00000000-0000-4000-8000-000000000000", "sub": "user-1",
			"email": "me@example.com", "access": "at-live", "refresh": "rt-live",
			"expires": time.Now().Add(time.Hour), "scopes": []string{"chatgpt.tokens.use.direct"},
		},
	}})
	if err := os.WriteFile(path, stored, 0o600); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)

	asks := []struct{ path, body string }{
		{"/v1/chat/completions", `{"model":"chatgpt-api/gpt-5.5","messages":[{"role":"user","content":"ping"}]}`},
		{"/v1/messages", `{"model":"chatgpt-api/gpt-5.5","max_tokens":64,"messages":[{"role":"user","content":"ping"}]}`},
		{"/v1/responses", `{"model":"chatgpt-api/gpt-5.5","input":"ping"}`},
	}
	for _, ask := range asks {
		t.Run("legacy login"+ask.path, func(t *testing.T) {
			if code, out := post(t, ask.path, ask.body); code != http.StatusNotFound {
				t.Fatalf("legacy account answered with %d: %s", code, out)
			}
		})
	}
	// A pre-existing endpoint using the same ID still serves under its
	// configured address and key.
	relay := &fake{t: t, reply: piReply}
	server := httptest.NewServer(relay)
	t.Cleanup(server.Close)
	config := mustJSON(map[string]any{"providers": []provider.Provider{{
		ID: oldID, Name: "Stored relay", Key: "relay-key", Responses: server.URL + "/v1",
		Models: []string{"gpt-5.5"},
	}}})
	if err := os.WriteFile(provider.Path(), config, 0o600); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	for _, ask := range asks {
		t.Run("saved endpoint"+ask.path, func(t *testing.T) {
			code, out := post(t, ask.path, ask.body)
			if code != http.StatusOK || !strings.Contains(out, "a cat") {
				t.Fatalf("stored endpoint: %d %s", code, out)
			}
			if relay.path != "/v1/responses" || relay.head.Get("Authorization") != "Bearer relay-key" || modelOf(relay.got) != "gpt-5.5" {
				t.Fatalf("unexpected request to stored endpoint: %s, body %s", relay.path, relay.got)
			}
		})
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, stored) {
		t.Fatalf("legacy login file changed or could not be read: %v", err)
	}
}
