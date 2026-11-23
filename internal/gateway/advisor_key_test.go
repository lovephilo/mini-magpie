package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestNativeAdvisorHeldToTheKeysModels(t *testing.T) {
	fresh(t)
	up, url := newBillingUpstream(t)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: url, Models: []string{"claude-sonnet-5-5"}}); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Held")
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: []string{"relay/claude-sonnet-5-5"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	const turn = `{"model":"relay/claude-sonnet-5-5","max_tokens":100,"messages":[{"role":"user","content":"hello"}]`
	ask := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+secrets[0])
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	const advisor = `[{"type":"advisor_20260301","name":"advisor","model":"claude-opus-5-5"}]`
	for _, tools := range []string{`,"tools":` + advisor, `,"tools":[],"tools":` + advisor} {
		if rec := ask(turn + tools + "}"); rec.Code != http.StatusForbidden {
			t.Fatalf("secondary model: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := ask(turn + `}`); rec.Code != http.StatusOK {
		t.Fatalf("permitted model: %d %s", rec.Code, rec.Body)
	}
	if got := up.last(t); strings.Contains(got, `"advisor_`) {
		t.Fatalf("unexpected server tool in upstream request: %s", got)
	}
}
