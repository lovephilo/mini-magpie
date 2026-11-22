package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A streamed test is read to the model's first word: a stream answered 200
// that then fails says what failed, one that thinks or answers is
// answered, and a request that doesn't stream is taken at its status, as
// before.
func TestProbeReadsTheStream(t *testing.T) {
	streams := map[string][]string{
		"fails":     {`{"choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`, `{"error":{"message":"empty response content","code":500}}`},
		"thinks":    {`{"choices":[{"index":0,"delta":{"reasoning_content":"hmm"}}]}`, `{"error":{"message":"late"}}`},
		"says":      {`{"choices":[{"index":0,"delta":{"content":"hi"}}]}`, `[DONE]`},
		"anthropic": {`{"type":"message_start","message":{}}`, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`},
		"responses": {`{"type":"response.created","response":{}}`, `{"type":"response.failed","response":{"error":{"code":"server_error","message":"model fell over"}}}`},
		"quiet":     {`{"choices":[{"index":0,"delta":{}}]}`, `[DONE]`},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		for _, d := range streams[strings.TrimPrefix(r.URL.Path, "/")] {
			fmt.Fprintf(rw, "data: %s\n\n", d)
		}
	}))
	defer srv.Close()
	p := Provider{ID: "relay", Chat: srv.URL}
	want := map[string]string{
		"fails": "empty response content", "thinks": "", "says": "", "quiet": "",
		"anthropic": "Overloaded", "responses": "model fell over",
	}
	for name, msg := range want {
		r := probe(context.Background(), p, Chat, srv.URL+"/"+name, []byte(`{"model":"m","stream":true}`), "m", testWait)
		if r.OK != (msg == "") || r.Error != msg {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := probe(context.Background(), p, Chat, srv.URL+"/fails", []byte(`{"model":"m"}`), "m", testWait); !r.OK {
		t.Errorf("not streamed: %+v", r)
	}
}

// Which providers' models can each be tested, and why not (ARNO on
// Discord: 有些provider里的模型可以右击检测，有些却不可以): a key's, and a
// sign-in's sent requests at an endpoint (Claude, Codex, Copilot), can; a
// classifier can't, nor a sign-in reached only through its agent's own API.
func TestModelTest(t *testing.T) {
	for _, c := range []struct {
		p    Provider
		want string
	}{
		{Provider{ID: "relay", Chat: "https://relay.test/v1"}, ""},
		{Provider{ID: "claude", Anthropic: "https://api.anthropic.com", Account: &Account{Agent: "claude"}}, ""},
		{Provider{ID: "codex", Responses: CodexBase, Account: &Account{Agent: "codex"}}, ""},
		{Provider{ID: "copilot", Chat: "https://api.githubcopilot.com", Account: &Account{Agent: "copilot"}}, ""},
		{Provider{ID: "kiro", Key: "k", Account: &Account{Agent: "kiro"}}, "own-api"},
		{Provider{ID: "cursor", Account: &Account{Agent: "cursor"}}, "own-api"},
		// System One's models are each asked a question of their own, and
		// Workers AI's in its envelope
		{Provider{ID: "jev", Decide: "https://decide.test/v1"}, ""},
		{Provider{ID: "cf", Decide: "https://api.cloudflare.com/client/v4/accounts/a/ai/run"}, ""},
	} {
		if got := c.p.ModelTest(); got != c.want {
			t.Errorf("%s: %q, want %q", c.p.ID, got, c.want)
		}
	}
	r := Provider{ID: "jev", Decide: "https://decide.test/v1", Chat: "https://decide.test/v1"}.TestModels(context.Background(), []string{"jev-latest"})[0]
	if r.OK || r.Error == "" {
		t.Errorf("a classifier's model was tested: %+v", r)
	}
}
