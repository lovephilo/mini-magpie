package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The status line reports an active session's route to authorized callers.
func TestStatuslineEndpoint(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"ok","model":"m1","choices":[{"message":{"role":"assistant","content":"hi"}}]}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "alpha", Name: "Alpha", Key: "alpha-one", Chat: up.URL + "/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Host", "Display", "Budget")
	if _, err := access.Update("access-key", access.Change{Key: keys[1].ID, ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Update("limit-key", access.Change{Key: keys[2].ID, Limit: &access.Limit{Period: "day", Tokens: 1_000_000}}); err != nil {
		t.Fatal(err)
	}
	h := lanGuard(New().Handler())
	do := func(method, target, from, secret, body string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.RemoteAddr = from
		if secret != "" {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const here, host = "127.0.0.1:5000", "192.168.1.9:5000"

	// a turn of the session, so it has a route
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"alpha/m1","messages":[{"role":"user","content":"hi"}]}`))
	req.RemoteAddr = here
	req.Header.Set(SessionHeader, "6f1d2c3a")
	if w := httptest.NewRecorder(); func() int { h.ServeHTTP(w, req); return w.Code }() != 200 {
		t.Fatal("the session's turn failed")
	}

	const claudeCode = `{"cwd":"/home/me","session_id":"6f1d2c3a","version":"2.1.296"}`
	// this computer: no key, as the CLI is
	if c, b := do("POST", StatuslinePath, here, "", claudeCode); c != 200 || b != "→ alpha/m1\n" {
		t.Errorf("POST from this computer: %d %q", c, b)
	}
	if c, b := do("GET", StatuslinePath+"?session=6f1d2c3a", here, "", ""); c != 200 || b != "→ alpha/m1\n" {
		t.Errorf("GET ?session= from this computer: %d %q", c, b)
	}
	if c, b := do("POST", StatuslinePath, here, "", ""); c != 200 || b != "\n" {
		t.Errorf("POST with no body: %d %q", c, b)
	}

	// another machine (the Docker host): a gateway key or nothing
	for _, m := range []string{"GET", "POST"} {
		if c, b := do(m, StatuslinePath, host, "", claudeCode); c != http.StatusUnauthorized || strings.Contains(b, "alpha") {
			t.Errorf("%s from another machine with no key: %d %q", m, c, b)
		}
		if c, b := do(m, StatuslinePath, host, "not-a-key", claudeCode); c != http.StatusUnauthorized || strings.Contains(b, "alpha") {
			t.Errorf("%s from another machine with a wrong key: %d %q", m, c, b)
		}
	}
	if c, b := do("POST", StatuslinePath, host, secrets[0], claudeCode); c != 200 || b != "→ alpha/m1\n" {
		t.Errorf("POST from another machine with a key: %d %q", c, b)
	}
	// a read-only key reads the accounts' use, and is told no route
	if c, b := do("POST", StatuslinePath, host, secrets[1], claudeCode); c != 200 || b != "\n" {
		t.Errorf("POST with a read-only key: %d %q", c, b)
	}
	// a key held to a budget is told none of the accounts
	if c, b := do("POST", StatuslinePath, host, secrets[2], claudeCode); c != http.StatusForbidden || strings.Contains(b, "alpha 5h") {
		t.Errorf("POST with a held key: %d %q", c, b)
	}
}
