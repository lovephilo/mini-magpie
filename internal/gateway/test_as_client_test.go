package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// clientOnlyRelay only serves requests sent with Codex headers.
type clientOnlyRelay struct {
	mu   sync.Mutex
	head http.Header
	body map[string]any
	path string
}

func (f *clientOnlyRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.head, f.path, f.body = r.Header.Clone(), r.URL.Path, nil
	json.Unmarshal(b, &f.body)
	f.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "codex_") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		io.WriteString(w, `{"error":{"message":"This account only allows Codex official clients","type":"forbidden"}}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	switch {
	case strings.HasSuffix(r.URL.Path, "/responses"):
		io.WriteString(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n")
	default:
		io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n")
	}
}

func (f *clientOnlyRelay) last() (http.Header, map[string]any, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.head, f.body, f.path
}

// A Codex relay test sends a streamed, unstored Responses request.
func TestModelTestAsClient(t *testing.T) {
	fresh(t)
	f := &clientOnlyRelay{}
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt-5.5"},
		Chat: up.URL + "/v1", Responses: up.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	p, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	test := func(client, model string) provider.Result {
		t.Helper()
		return p.TestModels(provider.TestAs(context.Background(), client), []string{model})[0]
	}

	// as magpie asks: turned away, though Codex's own requests are served
	if r := test("", "gpt-5.5"); r.OK || r.Status != 403 {
		t.Fatalf("plain test: %+v", r)
	}
	if got := p.TestClients(); len(got) != 1 || got[provider.ClientCodex] != "" {
		t.Errorf("test clients: %q", got)
	}

	r := test(provider.ClientCodex, "gpt-5.5")
	head, body, path := f.last()
	if !r.OK || r.Protocol != provider.Responses || path != "/v1/responses" {
		t.Fatalf("as Codex: %+v on %s", r, path)
	}
	if !strings.HasPrefix(head.Get("User-Agent"), "codex_cli_rs/") || head.Get("Originator") != "codex_cli_rs" || head.Get("Authorization") != "Bearer k" {
		t.Errorf("as Codex, headers: %v", head)
	}
	if body["stream"] != true || body["store"] != false {
		t.Errorf("as Codex, body: %v", body)
	}
}
