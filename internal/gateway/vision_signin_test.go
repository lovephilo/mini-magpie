package gateway

import (
	"net/http"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Automatic image recognition gives a ready provider precedence over a
// revoked ChatGPT account. It can still name that model as unavailable
// when there is no other provider that sees images.
func TestAutoVisionPassesOverASignedOutAccount(t *testing.T) {
	codexSignedIn(t)
	revokedUpstream(t, codexAccessToken(t))
	p, err := provider.Find("codex")
	if err != nil {
		t.Fatal(err)
	}
	p.Models = []string{"gpt-5.5"}
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	const ref = "codex/gpt-5.5"
	yes := true
	if err := provider.SetModelImage(ref, &yes); err != nil {
		t.Fatal(err)
	}
	if got, ready := autoVision(); got != ref || !ready {
		t.Fatalf("autoVision = %q, %v with ChatGPT signed in", got, ready)
	}
	if code, body := post(t, "/v1/responses", `{"model":"codex/gpt-5.5","input":"ping"}`); code != http.StatusUnauthorized {
		t.Fatalf("revoked ChatGPT request returned %d: %s", code, body)
	}
	if lapse := codexLapsed(t, "me@example.com"); !strings.Contains(lapse, "sign in again") {
		t.Fatalf("revoked account has no sign-in notice: %q", lapse)
	}
	if got, ready := autoVision(); got != ref || ready {
		t.Fatalf("autoVision = %q, %v with no ready provider", got, ready)
	}

	seeing(t, provider.Provider{ID: "keyed", Chat: "http://keyed.invalid/v1"}, 1)
	if got, ready := autoVision(); got != "keyed/eye" || !ready {
		t.Fatalf("autoVision = %q, %v with another provider ready", got, ready)
	}
}
