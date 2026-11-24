package gateway

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gwtool"
	"github.com/lovephilo/mini-magpie/internal/pluginrt"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The tool point's web search with plugins/search on and off, for a user
// with a search API and a provider that searches by itself. On,
// magpie offers its web_search to a model that can't search and answers
// it with the API or the provider's search tool. Off, it offers none,
// the request goes to the vendor without it, and a search asked of magpie
// anyway (the search MCP server, Codex's in ChatGPT's place) says the
// plugin is off without asking the API or the provider. A vendor that
// searches by itself is sent its own web_search either way.
func TestSearchOnAndOff(t *testing.T) {
	fresh(t)
	relay, seen := relayOfEvery(t)
	searcher, upstream := newOwnSearchTestProvider(t)
	f := newSearchAPIs(t)
	if err := provider.SetSearchAPI(f.api("tavily", "tvly-k")); err != nil {
		t.Fatal(err)
	}
	s := New()
	ask := func(native bool) string {
		t.Helper()
		p := provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"custom-model"}, Searches: native}
		if native {
			p.Anthropic = relay.URL
		} else {
			p.Chat = relay.URL + "/v1"
		}
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
		_, before := seen()
		body := `{"model":"relay/custom-model","max_tokens":100,"messages":[{"role":"user","content":"news?"}],"tools":[{"name":"Read","input_schema":{"type":"object"}},{"type":"web_search_20250305","name":"web_search"}]}`
		if code, reply := post(t, "/v1/messages", body); code != 200 {
			t.Fatalf("native %v: %d %s", native, code, reply)
		}
		paths, bodies := seen()
		if len(bodies) != len(before)+1 {
			t.Fatalf("native %v: upstream calls %v", native, paths[len(before):])
		}
		sent := bodies[len(bodies)-1]
		if !strings.Contains(sent, "Read") {
			t.Fatalf("native %v: the agent's own tool was dropped: %s", native, sent)
		}
		return sent
	}
	mcp := func() (string, error) {
		return s.searchMCPRun(httptest.NewRequest("POST", "/mcp/search", nil), "latest go", nil, nil)
	}

	// on
	if !CanSearch() || !canSearchFor(provider.Provider{}) || !searchesOwn(searcher) {
		t.Fatal("on: magpie's search not offered")
	}
	if !strings.Contains(ask(false), "web_search") {
		t.Error("on: a model that can't search wasn't given magpie's web_search")
	}
	if !strings.Contains(ask(true), "web_search_20250305") {
		t.Error("on: a vendor that searches by itself wasn't sent its own web_search")
	}
	if _, err := mcp(); err != nil {
		t.Errorf("on: MCP search: %v", err)
	}
	if _, _, err := s.apiSearch(context.Background(), "latest go"); err != nil {
		t.Errorf("on: API search: %v", err)
	}
	if _, _, err := s.webSearch(searchingOn(context.Background(), searcher), "latest go"); err != nil {
		t.Errorf("on: provider search: %v", err)
	}
	f.mu.Lock()
	asked := len(f.asked)
	f.mu.Unlock()
	searched := upstream.asks.Load()
	if asked == 0 || searched == 0 {
		t.Fatalf("on: the API was asked %d times, the provider %d", asked, searched)
	}

	// off
	withoutSearch(t)
	if CanSearch() || canSearchFor(provider.Provider{}) || canSearchFor(searcher) || searchesOwn(searcher) {
		t.Error("off: magpie's search still offered")
	}
	if sent := ask(false); strings.Contains(sent, "web_search") {
		t.Errorf("off: magpie's web_search offered: %s", sent)
	}
	if !strings.Contains(ask(true), "web_search_20250305") {
		t.Error("off: a vendor that searches by itself lost its own web_search")
	}
	if _, err := mcp(); err == nil || !strings.Contains(err.Error(), "Plugins › Built-in") {
		t.Errorf("off: MCP search said %v, not that the plugin is off", err)
	}
	for _, ctx := range []context.Context{context.Background(), searchingOn(context.Background(), searcher)} {
		if _, _, err := s.webSearch(ctx, "latest go"); !errors.Is(err, errSearchOff) {
			t.Errorf("off: search said %v", err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.asked) != asked || upstream.asks.Load() != searched {
		t.Errorf("off: API calls %d, provider calls %d", len(f.asked)-asked, upstream.asks.Load()-searched)
	}
}

// The magpie serving the gateway, and only while it serves, offers
// magpie's tools only as their plugins serve them (gwtool.Gate): with
// plugins/search off, not its web search.
func TestServingGatesTools(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:0") // never where a magpie runs
	if err := pluginrt.Set("search", false); err != nil {
		t.Fatal(err)
	}
	searchOn()
	defer func() { searchOn = serveSearch() }()
	if !gwtool.Served(gwtool.WebSearch) {
		t.Fatal("gated before serving")
	}
	s := New()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.lnMu.Lock()
		ln := s.ln
		s.lnMu.Unlock()
		if ln != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("gateway did not bind")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// the listener is set before ListenAndServe gates the tools, and the
	// HTTP server only starts after: wait for the gate, not for the
	// listener (#6016, red in a full -race run on a loaded mote)
	deadline = time.Now().Add(10 * time.Second)
	for gwtool.Served(gwtool.WebSearch) {
		if time.Now().After(deadline) {
			t.Error("serving, with the plugin off: web search still served")
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !gwtool.Served(gwtool.WebSearch) {
		t.Error("gate held after serving ended")
	}
}
