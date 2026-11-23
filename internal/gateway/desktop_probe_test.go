package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

// relayNeedsCacheKey answers as CyberCaius's AnyRouter did a request
// without a prompt_cache_key.
func relayNeedsCacheKey(body []byte) (int, string) {
	if gjson.GetBytes(body, "prompt_cache_key").String() == "" {
		return 400, `{"error":{"message":"Arouter: prompt_cache_key is required (request id: x)","type":"invalid_request_error"},"type":"error"}`
	}
	return 0, ""
}

// magpie's own cache key goes only to OpenAI's API and a provider the user
// added by its address; a vendor's preset, a signed-in account and a
// plugin get none. A relay that turns the field away is asked again
// without it, once.
func TestOwnCacheKey(t *testing.T) {
	for _, c := range []struct {
		p    provider.Provider
		want bool
	}{
		{provider.Provider{ID: "relay", Chat: "https://relay.example/v1"}, true},
		{provider.Provider{ID: "openai", Preset: "openai", Responses: "https://api.openai.com/v1"}, true},

		{provider.Provider{ID: "deepseek", Preset: "deepseek", Chat: "https://api.deepseek.com/v1"}, false},
		{provider.Provider{ID: "codex", Account: &provider.Account{}, Responses: "https://chatgpt.com/backend-api/codex"}, false},
		{provider.Provider{ID: "relay-own", Chat: "https://relay.example/v1", ExtraBody: provider.ExtraBody{"prompt_cache_key": json.RawMessage(`"${sessionId}"`)}}, false},
		{provider.Provider{ID: "relay-forced", Chat: "https://relay.example/v1", ExtraBody: provider.ExtraBody{"!prompt_cache_key": json.RawMessage(`"k"`)}}, false},
	} {
		if got := ownCacheKey(c.p); got != c.want {
			t.Errorf("ownCacheKey(%s) = %v", c.p.ID, got)
		}
	}

	refusing := func(body []byte) (int, string) {
		if gjson.GetBytes(body, "prompt_cache_key").Exists() {
			return 400, `{"error":{"message":"Unrecognized request argument supplied: prompt_cache_key"}}`
		}
		return 0, ""
	}
	f := &fake{t: t, reply: deepseekReply, refuse: refusing}
	setup(t, provider.Chat, f)
	srv := New()
	for turn := range 2 {
		calls := f.calls
		req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"fake/m1","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"hi"}]}`))
		req.Header.Set("x-api-key", Token)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("turn %d: %d %s", turn+1, rec.Code, rec.Body)
		}
		if n, want := f.calls-calls, 2-turn; n != want {
			t.Errorf("turn %d: %d upstream calls, want %d", turn+1, n, want)
		}
	}
}

// magpie's message after "天翼云: ": a relay's error whose message is
// its own upstream's refusal. The 天翼云 relay wraps that whole body as
// its message in turn, so magpie's reading of it said it word for word.
// withThinkingEnabled leaves a request that thinks as it is, and gives
// one that doesn't the least budget under a limit raised past it.
func TestWithThinkingEnabled(t *testing.T) {
	for in, want := range map[string]string{
		`{"max_tokens":16,"temperature":0}`:                    `{"max_tokens":1040,"thinking":{"budget_tokens":1024,"type":"enabled"}}`,
		`{"max_tokens":8000,"thinking":{"type":"disabled"}}`:   `{"max_tokens":8000,"thinking":{"budget_tokens":1024,"type":"enabled"}}`,
		`{"max_tokens":2,"thinking":{"type":"between_tools"}}`: `{"max_tokens":1026,"thinking":{"budget_tokens":1024,"type":"enabled"}}`,
	} {
		got, ok := withThinkingEnabled([]byte(in))
		var a, b any
		if !ok || json.Unmarshal(got, &a) != nil || json.Unmarshal([]byte(want), &b) != nil || !jsonEqual(a, b) {
			t.Errorf("withThinkingEnabled(%s) = %s %v, want %s", in, got, ok, want)
		}
	}
	for _, in := range []string{`{"thinking":{"type":"enabled","budget_tokens":2048}}`, `{"thinking":{"type":"adaptive"}}`, `not json`} {
		if _, ok := withThinkingEnabled([]byte(in)); ok {
			t.Errorf("withThinkingEnabled(%s) changed it", in)
		}
	}
}
