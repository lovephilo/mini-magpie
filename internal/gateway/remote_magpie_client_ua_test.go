package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Remote magpies preserve caller identity and pass the requested User-Agent.
func TestRemoteMagpieTakesClientsHeaders(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, ua, originator, agent, reply string
		proto                                          provider.Protocol
	}{
		{"messages", "/v1/messages", `{"model":"office/relay/m1","max_tokens":10,"messages":[{"role":"user","content":"hi"}]}`,
			"example-client/1.0", "", "example-client",
			`{"id":"m","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`, provider.Anthropic},
		{"codex", "/v1/responses", `{"model":"office/relay/m1","input":"hi","stream":false}`,
			"codex_cli_rs/0.159.2 (Mac OS 26.6.0; arm64) kitty", "codex_cli_rs", "codex",
			`{"id":"r","object":"response","model":"m1","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello"}]}],"usage":{"input_tokens":1,"output_tokens":1}}`, provider.Responses},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			var mu sync.Mutex
			var atRelay, atRemote *http.Request
			relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				mu.Lock()
				atRelay = r.Clone(context.Background())
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, tc.reply)
			}))
			t.Cleanup(relay.Close)
			p := provider.Provider{ID: "relay", Key: "relay-key", Models: []string{"m1"}}
			if tc.proto == provider.Anthropic {
				p.Anthropic = relay.URL
				p.MagpieUserAgent = false
			} else {
				p.Responses = relay.URL + "/v1"
			}
			if err := provider.Save(p); err != nil {
				t.Fatal(err)
			}
			there := New().Handler()
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == strings.Split(tc.path, "?")[0] {
					mu.Lock()
					atRemote = r.Clone(context.Background())
					mu.Unlock()
				}
				there.ServeHTTP(w, r)
			}))
			t.Cleanup(remote.Close)
			if err := provider.Save(provider.Provider{ID: "office", Preset: provider.RemoteMagpiePreset, Chat: remote.URL, Key: "remote-key"}); err != nil {
				t.Fatal(err)
			}
			office, _ := provider.Find("office")
			if _, err := office.Fetch(context.Background()); err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
			req.RemoteAddr = "127.0.0.1:51000" // the agent runs on this computer
			req.Header.Set("User-Agent", tc.ua)
			if tc.originator != "" {
				req.Header.Set("originator", tc.originator)
			}
			req.Header.Set("x-app", "cli")
			req.Header.Set("Authorization", "Bearer "+TokenFor(tc.agent))
			req.Header.Set(SessionHeader, "ses-ua")
			rec := httptest.NewRecorder()
			New().Handler().ServeHTTP(rec, req)
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), "hello") {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
			mu.Lock()
			defer mu.Unlock()
			if atRemote == nil || atRelay == nil {
				t.Fatalf("asked: remote %v, relay %v", atRemote != nil, atRelay != nil)
			}

			// the remote magpie was asked as magpie, the agent's named
			if ua := atRemote.Header.Get("User-Agent"); ua != magpieUA() {
				t.Errorf("the remote magpie was sent User-Agent %q, want %q", ua, magpieUA())
			}
			if got := atRemote.Header.Get(ClientUAHeader); got != tc.ua {
				t.Errorf("the remote magpie was sent %s %q, want %q", ClientUAHeader, got, tc.ua)
			}
			// and takes what it was told, as withCaller reads it there
			c := callerFrom(atRemote)
			if c.agent != tc.agent || c.via == "" || c.hops != 1 || c.ua != tc.ua || !c.relayed {
				t.Errorf("the remote took agent %q via %q hops %d ua %q relayed %v; want %s, a computer, 1, %q, true",
					c.agent, c.via, c.hops, c.ua, c.relayed, tc.agent, tc.ua)
			}

			// the remote's relay is sent the agent's own (#179), never
			// magpie's headers
			if atRelay.Header.Get("User-Agent") != tc.ua || atRelay.Header.Get("originator") != tc.originator {
				t.Errorf("the relay was sent User-Agent %q originator %q", atRelay.Header.Get("User-Agent"), atRelay.Header.Get("originator"))
			}
			for k := range atRelay.Header {
				if strings.HasPrefix(strings.ToLower(k), "x-magpie-") {
					t.Errorf("the relay was sent %s", k)
				}
			}
			if a := atRelay.Header.Get("Authorization"); a != "" && a != "Bearer relay-key" {
				t.Errorf("the relay was sent Authorization %q", a)
			}

			// the remote records the call as the agent's, via this computer
			var got usage.Record
			for range 200 {
				for _, r := range usage.Load(time.Time{}) {
					if r.Provider == "relay" {
						got = r
					}
				}
				if got.Provider != "" {
					break
				}
				mu.Unlock()
				time.Sleep(20 * time.Millisecond)
				mu.Lock()
			}
			if got.Agent != tc.agent || got.Via == "" || got.Session != "ses-ua" {
				t.Errorf("the remote recorded agent %q via %q session %q; want %s, a computer, ses-ua", got.Agent, got.Via, got.Session, tc.agent)
			}
		})
	}
}
