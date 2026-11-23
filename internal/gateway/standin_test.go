package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Adam on Discord: Codex's auto-review was answered 404 magpie knows no
// model "codex-auto-review". A Codex auto-review goes to the model its
// turns went to, as Codex reviews on the conversation's model; before any
// turn it is still turned away.
func TestCodexAutoReviewReachesItsTurnsModel(t *testing.T) {
	setHome(t, t.TempDir())
	f := &fake{t: t}
	setup(t, provider.Chat, f)
	p, _ := provider.Find("fake")
	p.Models = []string{"m1", "m2"}
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	ask := func(s *Server, model string, review bool) *httptest.ResponseRecorder {
		f.got = nil
		f.reply = sse(
			`data: {"id":"c1","choices":[{"index":0,"delta":{"content":"ok"}}]}`,
			`data: {"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`,
			`data: [DONE]`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"`+model+`","input":"review this","stream":true}`))
		req.Header.Set("User-Agent", "codex_cli_rs/0.162.0 (Mac OS 26.2.0; arm64) Apple_Terminal/455")
		// Codex, known here by its token, as the agents package isn't
		// there to name its User-Agent
		req.Header.Set("Authorization", "Bearer "+TokenFor("codex"))
		if review {
			req.Header.Set("x-openai-subagent", "guardian")
		}
		s.Handler().ServeHTTP(rec, req)
		return rec
	}

	s := New()
	if rec := ask(s, "codex-auto-review", true); rec.Code != 404 {
		t.Fatalf("a review before any turn: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ask(s, "fake/m1", false); rec.Code != 200 {
		t.Fatalf("a turn: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ask(s, "codex-auto-review", true); rec.Code != 200 || modelOf(f.got) != "m1" {
		t.Fatalf("the review after a turn: %d %s, upstream %s", rec.Code, rec.Body.String(), f.got)
	}
	// another unknown name, not a review, is still turned away
	if rec := ask(s, "gpt-nope", false); rec.Code != 404 {
		t.Fatalf("an unknown turn model: %d", rec.Code)
	}
}
