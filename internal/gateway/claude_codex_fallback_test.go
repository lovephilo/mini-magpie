package gateway

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestMessagesEndpointFallsBackToChatGPT(t *testing.T) {
	for _, stream := range []bool{true, false} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			codexSignedIn(t)
			primary := &downThenUp{down: true}
			up := httptest.NewServer(primary)
			t.Cleanup(up.Close)
			if err := provider.Save(provider.Provider{
				ID: "messages-relay", Key: "relay-key", Anthropic: up.URL,
				Models: []string{"claude-opus-5-5"}, Fallback: []string{"codex/gpt-5.5"},
			}); err != nil {
				t.Fatal(err)
			}
			codex := &fake{t: t, ctype: "none", reply: sse(
				`data: {"type":"response.created","response":{"id":"r1","model":"gpt-5.5"}}`,
				`data: {"type":"response.output_text.delta","delta":"pong"}`,
				`data: {"type":"response.completed","response":{"id":"r1","status":"completed","usage":{"input_tokens":7,"output_tokens":1}}}`)}
			backend := httptest.NewServer(codex)
			t.Cleanup(backend.Close)
			was := provider.CodexBase
			provider.CodexBase = backend.URL + "/backend-api/codex"
			t.Cleanup(func() { provider.CodexBase = was })

			s := New()
			body := fmt.Sprintf(`{"model":"messages-relay/claude-opus-5-5","max_tokens":50,"stream":%t,"messages":[{"role":"user","content":"ping"}]}`, stream)
			code, reply := sendTo(s, "/v1/messages", body)
			if code != http.StatusOK || !strings.Contains(reply, "pong") {
				t.Fatalf("ChatGPT fallback: %d %s", code, reply)
			}
			if codex.path != "/backend-api/codex/responses" || modelOf(codex.got) != "gpt-5.5" || codex.head.Get("chatgpt-account-id") != "acct-1" {
				t.Fatalf("wrong ChatGPT request: %s, account %q, body %s", codex.path, codex.head.Get("chatgpt-account-id"), codex.got)
			}
			if route := lastRoute(s); len(route.Tries) != 2 || route.Tries[0].Status != http.StatusTooManyRequests || route.Tries[1].ID != "codex" {
				t.Fatalf("fallback route: %+v", route.Tries)
			}
		})
	}
}
