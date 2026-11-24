package codex

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestCompactFailsAndContext(t *testing.T) {
	var f CompactFails
	key := CompactKey([]byte(`{"model":"gpt-5.5","prompt_cache_key":"thread-1"}`))
	if key == "" {
		t.Fatal("expected non-empty compact key")
	}
	for range CompactFailsMost - 1 {
		f.Failed(key, http.StatusBadGateway, "upstream failed")
		if _, held := f.Held(key, "gpt-5.5"); held {
			t.Fatal("held too early")
		}
	}
	// Auth failures must not trip the compaction guard.
	f.Failed(key, http.StatusUnauthorized, "unauthorized")
	if _, held := f.Held(key, "gpt-5.5"); held {
		t.Fatal("401 must not trip compact guard")
	}
	f.Failed(key, http.StatusBadGateway, "upstream failed")
	if msg, held := f.Held(key, "gpt-5.5"); !held || !strings.Contains(msg, "gpt-5.5") {
		t.Fatalf("expected held message, got held=%v msg=%q", held, msg)
	}
	f.Done(key)
	if _, held := f.Held(key, "gpt-5.5"); held {
		t.Fatal("Done must clear held state")
	}

	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if WantsWhole(r.Context()) || InCompaction(r.Context()) || AsksCompaction(r.Context()) {
		t.Fatal("unexpected compaction flags on fresh request")
	}
	r = AskWhole(AskCompaction(r))
	if !WantsWhole(r.Context()) || !InCompaction(r.Context()) || !AsksCompaction(r.Context()) {
		t.Fatal("expected compaction flags set")
	}
	r = AskAsSent(r)
	if !InCompaction(r.Context()) || AsksCompaction(r.Context()) {
		t.Fatal("AskAsSent must keep InCompaction true and clear AsksCompaction")
	}
}

func TestDroppedAndReset(t *testing.T) {
	mk := func(code int, body string) *http.Response {
		return &http.Response{
			StatusCode: code,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	}
	// Small 503 is untouched.
	small := Dropped(mk(http.StatusServiceUnavailable, "upstream connect error or disconnect/reset before headers"), DropBody-1)
	b, _ := io.ReadAll(small.Body)
	if Reset(small.StatusCode, b) {
		t.Fatalf("small 503 should not be rewritten: %s", b)
	}
	// Large 503 and any 507 from Envoy are rewritten to retryable 503 JSON.
	for _, tc := range []struct {
		code int
		size int
		body string
	}{
		{http.StatusServiceUnavailable, DropBody, "upstream connect error or disconnect/reset before headers"},
		{http.StatusInsufficientStorage, 100, "exceeded request buffer limit while retrying upstream"},
	} {
		out := Dropped(mk(tc.code, tc.body), tc.size)
		got, _ := io.ReadAll(out.Body)
		if out.StatusCode != http.StatusServiceUnavailable || !Reset(out.StatusCode, got) {
			t.Fatalf("code=%d size=%d -> status=%d body=%s", tc.code, tc.size, out.StatusCode, got)
		}
	}
}

func TestLimitsAndImageLaneIsolation(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	h := http.Header{
		"X-Codex-Active-Limit":                {"imagegen_premium"},
		"X-Codex-Primary-Used-Percent":        {"50"},
		"X-Codex-Primary-Window-Minutes":      {"1440"},
		"X-Codex-Primary-Reset-After-Seconds": {"600"},
	}
	if ls := HeaderLimits(h, now); ls != nil {
		t.Fatalf("image headers leaked to chat limits: %+v", ls)
	}
	if _, ok := HeaderCredits(h); ok {
		t.Fatal("image headers leaked to chat credits")
	}
	l, ok := ImageHeaderLimit(h, now)
	if !ok || l.Used != 50 || l.Span != 24*time.Hour {
		t.Fatalf("unexpected image header limit: ok=%v l=%+v", ok, l)
	}
}

func TestTurnStateAndClientMetadata(t *testing.T) {
	p := provider.Provider{Account: &provider.Account{Agent: "codex", User: "Alice@Example.com"}}
	acct := TurnAccount(p, http.Header{"Chatgpt-Account-Id": {"ws-1"}})
	turn := TurnKey("thr-1", "turn-1")
	HeardTurnState(acct, turn, &http.Response{Header: http.Header{"X-Codex-Turn-State": {"state-abc"}}})
	if got := TurnStateOf(http.Header{}, acct, turn); got != "state-abc" {
		t.Fatalf("TurnStateOf = %q, want state-abc", got)
	}
	if got := TurnStateOf(http.Header{"X-Codex-Turn-State": {"state-abc"}}, acct+"-other", turn); got != "" {
		t.Fatalf("foreign account must not inherit turn state: %q", got)
	}

	body := []byte(`{"model":"gpt-5.5","client_metadata":{"x-codex-turn-state":"s1","keep":"yes"}}`)
	stripped := string(WithoutClientMetadata(body, "x-codex-turn-state"))
	if strings.Contains(stripped, "x-codex-turn-state") || !strings.Contains(stripped, `"keep":"yes"`) {
		t.Fatalf("WithoutClientMetadata = %s", stripped)
	}
}

func TestNamesAndOutRefusal(t *testing.T) {
	back := NamesBack([]protocol.Tool{{Name: "mcp:tool/name"}})
	if len(back) != 1 {
		t.Fatalf("expected renamed tool map, got %v", back)
	}
	p := provider.Provider{Account: &provider.Account{Agent: "codex", User: "u"}}
	if !OutRefusal(p, provider.Responses, http.StatusTooManyRequests, []byte(`{"error":{"type":"usage_limit_reached"}}`)) {
		t.Fatal("expected OutRefusal true")
	}
	if !HopHeader("Transfer-Encoding") || HopHeader("Authorization") {
		t.Fatal("unexpected HopHeader classification")
	}
}

func TestTierSuggestionsAndSignInHook(t *testing.T) {
	in := []byte(`{"model":"gpt-5.5","service_tier":"fast","input":"hi"}`)
	if got := string(FastTier(in)); !strings.Contains(got, `"service_tier":"priority"`) {
		t.Fatalf("FastTier = %s", got)
	}
	if got := string(WithServiceTier(in, "")); strings.Contains(got, "service_tier") {
		t.Fatalf("WithServiceTier empty = %s", got)
	}

	req := WithSuggestionsAsked(httptest.NewRequest(http.MethodPost, "/v1/responses", nil), "gpt-6-luna")
	if got := SuggestionsAskedOf(req); got != "gpt-6-luna" {
		t.Fatalf("SuggestionsAskedOf = %q, want gpt-6-luna", got)
	}

	t.Cleanup(SetSignInToken(func() (string, string, error) { return "tok-test", "acct-test", nil }))
	tok, acct, err := SignInToken()
	if err != nil || tok != "tok-test" || acct != "acct-test" {
		t.Fatalf("SignInToken = %q %q %v", tok, acct, err)
	}
}
