package provider

import (
	"testing"
)

// The policy shown beside ChatGPT accounts matches the actual switch.
func TestSignInMovesSaysWhatSwitchDoes(t *testing.T) {
	const agent, before, next = "codex", "me@example.com", "work@example.com"
	home := signIn(t)
	rememberLogins(true)
	codexSignIn(t, home, next, "r-work")
	rememberLogins(true)
	if err := SetLoginOn(agent, before, true); err != nil {
		t.Fatal(err)
	}
	LoginUsageVia(usedAt(agent, map[string]float64{before: 100, next: 10}))
	t.Cleanup(func() { LoginUsageVia(nil) })
	for _, c := range []struct {
		name, routing, mode string
		only, keep, back    bool
		share               float64
	}{
		{name: "smart", mode: "moves", share: SpentShare, back: true},
		{name: "in order", routing: Ordered, mode: "moves", share: 100, back: true},
		{name: "switch only", only: true, mode: "moves", share: SpentShare},
		{name: "keep one account", keep: true, mode: "kept"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := SetRouting(agent, c.routing); err != nil {
				t.Fatal(err)
			}
			if err := SetSwitchOnly(agent, c.only); err != nil {
				t.Fatal(err)
			}
			if err := SetKeepLogin(agent, c.keep); err != nil {
				t.Fatal(err)
			}
			if err := SwitchLogin(agent, before); err != nil {
				t.Fatal(err)
			}
			m := SignInMovesOf(agent)
			if m == nil || m.Mode != c.mode || m.Share != c.share || m.Back != c.back {
				t.Fatalf("policy: %+v, want mode %s share %g back %v", m, c.mode, c.share, c.back)
			}
			to, err := SwitchWhenSpent(t.Context(), agent)
			got, _ := liveLogin(agent)
			want := next
			if c.keep {
				want = before
			}
			if err != nil || got.User != want || !c.keep && to != next || c.keep && to != "" {
				t.Fatalf("switch: to %q, active %q, err %v; want active %q", to, got.User, err, want)
			}
		})
	}
	for _, id := range []string{"claude", "gemini"} {
		if SignInMovesOf(id) != nil {
			t.Errorf("historical subscription %q has a switch policy", id)
		}
	}
}
