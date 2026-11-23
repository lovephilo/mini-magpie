package provider

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agentenv"
)

const pagedOnceThenAgain = `{"data":[` +
	`{"id":"anthropic/mistralai/mistral-large-4-0","type":"model","display_name":"Mistral: Mistral Large 4","max_input_tokens":524288,"max_tokens":262144,"capabilities":null},` +
	`{"id":"anthropic/openai/gpt-6.1-sol","type":"model","display_name":"OpenAI: GPT-6.1 Sol","max_input_tokens":1050000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/openai/gpt-6.1-sol[1m]","type":"model","display_name":"OpenAI: GPT-6.1 Sol","max_input_tokens":1050000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/claude-sonnet-5.5","type":"model","display_name":"Anthropic: Claude Sonnet 5.5","max_input_tokens":1000000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/claude-sonnet-5.5[1m]","type":"model","display_name":"Anthropic: Claude Sonnet 5.5","max_input_tokens":1000000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/claude-sonnet-5.5:batch[1m]","type":"model","display_name":"Anthropic: Claude Sonnet 5.5 (batch)","max_input_tokens":1000000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/claude-opus-5","type":"model","display_name":"Anthropic: Claude Opus 5","max_input_tokens":1000000,"max_tokens":128000,"capabilities":null},` +
	`{"id":"anthropic/typesafe/jev-router[1m]","type":"model","display_name":"TypeSafe: Jev Router","max_input_tokens":1000000,"max_tokens":null,"capabilities":null},` +
	`{"id":"anthropic/cohere/command-a-plus","type":"model","display_name":"Cohere: Command A+","max_input_tokens":128000,"max_tokens":64000,"capabilities":null}` +
	`],"has_more":true,"first_id":"anthropic/mistralai/mistral-large-4-0",` +
	`"last_id":"anthropic/cohere/command-a-plus"}`

// oneHome gives a test a home of its own, so nothing it fetches is read
// from or written to the machine's own magpie.
func oneHome(t *testing.T) {
	t.Helper()
	isolate(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("PATH", h)
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
}

// A list that says it has more is a page of the vendor's catalog, not the
// catalog: a model the user picked that lives on a later page is not in
// this reply, and under the rule that a base which answers without a model
// has dropped it (#904) the pick would go with it, for good and with no way
// back. So a paged reply says nothing about what that base serves today:
// the base is treated as one that could not be asked, which keeps what it
// listed last time.
//
// Any /v1/models that paginates the way the Anthropic and OpenAI lists do
// is in this — the shape, not the vendor. OpenRouter is what was observed
// serving one; the check reads has_more and no host.
func TestFetchKeepsPicksWhenAModelListIsPaginated(t *testing.T) {
	oneHome(t)
	var paged atomic.Bool
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"data":[{"id":"gpt-a"},{"id":"anthropic/claude-opus-5"}]}`))
	}))
	defer chat.Close()
	// the whole list to begin with, then a page of it: claude-opus-5 is on
	// neither, so a reply read as the whole list drops it
	anthropic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if paged.Load() {
			w.Write([]byte(pagedOnceThenAgain))
			return
		}
		w.Write([]byte(`{"data":[{"id":"anthropic/claude-opus-5"},{"id":"claude-b"}]}`))
	}))
	defer anthropic.Close()

	if err := Save(Provider{ID: "paged", Name: "Paged", Key: "sk-p",
		Chat: chat.URL + "/v1", Anthropic: anthropic.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	fetch := func() ([]string, []string) {
		p, err := Find("paged")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Fetch(context.Background()); err != nil {
			t.Fatal(err)
		}
		p, _ = Find("paged")
		live, _, ok := p.live()
		if !ok {
			t.Fatal("no list kept")
		}
		return idsOf(live), p.Models
	}

	got, _ := fetch()
	if want := []string{"gpt-a", "anthropic/claude-opus-5", "claude-b"}; !slices.Equal(got, want) {
		t.Fatalf("list after the first round: %v, want %v", got, want)
	}
	p, _ := Find("paged")
	p.Models = []string{"gpt-a", "anthropic/claude-opus-5", "claude-b"}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}

	// the base answers with a page of its list, which leaves out both of the
	// models it listed. A page is not an answer, so neither is dropped.
	paged.Store(true)
	got, picks := fetch()
	if want := []string{"gpt-a", "anthropic/claude-opus-5", "claude-b"}; !slices.Equal(got, want) {
		t.Fatalf("list after the base answered with a page: %v, want %v", got, want)
	}
	if want := []string{"gpt-a", "anthropic/claude-opus-5", "claude-b"}; !slices.Equal(picks, want) {
		t.Fatalf("picks after the base answered with a page: %v, want %v", picks, want)
	}
}

// routeOpenRouterHost points openrouter.ai at addr and leaves every other host
// to be dialed as written, so a second vendor of a test can be served by its
// own server in the same fetch.
func routeOpenRouterHost(t *testing.T, addr string) {
	t.Helper()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, host string) (net.Conn, error) {
			if h, _, err := net.SplitHostPort(host); err == nil && strings.EqualFold(h, "openrouter.ai") {
				return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
			}
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, host)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = tr
	t.Cleanup(func() { http.DefaultClient.Transport = old })
}

// listSrv serves body at /v1/models, as a vendor's own base does.
