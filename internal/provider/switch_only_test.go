package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #1907 (foobra): Codex Desktop and the CLI on their own ChatGPT
// subscription, two accounts, no gateway in between. Switch-only is kept on
// Codex's subscription; with it on, the account Codex is signed in to
// running out still signs Codex in to the next one with room, in its own
// auth.json, and stays there till that one is spent too: the sign-in is
// what spends the accounts, so going back at the first's reset would
// leave the next part used (returnsToFirst). A providers.json
// that can't be read
// says switch-only: the user's choice is unknown, and failover through the
// gateway, magpie's own idea, isn't taken up on it.
func TestCodexSwitchOnlyStillSwitchesTheSignIn(t *testing.T) {
	home := signIn(t) // me@example.com, acct-1
	rememberLogins(true)
	codexSignIn(t, home, "spare@example.com", "r-spare")
	rememberLogins(true)
	codexSignIn(t, home, "me@example.com", "r-1")
	rememberLogins(true)
	used := map[string]float64{"acct-me@example.com": 100, "acct-spare@example.com": 20}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"plan_type": "plus", "rate_limit": map[string]any{
			"primary_window": map[string]any{"used_percent": used[r.Header.Get("chatgpt-account-id")], "limit_window_seconds": 18000}}})
	}))
	defer fake.Close()
	old := CodexBase
	CodexBase = fake.URL + "/backend-api/codex"
	t.Cleanup(func() { CodexBase = old })
	switched := func() string {
		t.Helper()
		loginUsageCache.Lock()
		loginUsageCache.m = nil
		loginUsageCache.Unlock()
		to, err := SwitchWhenSpent(context.Background(), "codex")
		if err != nil {
			t.Fatal(err)
		}
		return to
	}
	signedIn := func() string {
		t.Helper()
		var live codexAuth
		readJSON(filepath.Join(home, ".codex", "auth.json"), &live)
		return live.Tokens.RefreshToken
	}
	if err := SetLoginOn("codex", "spare@example.com", true); err != nil {
		t.Fatal(err)
	}

	if SwitchOnly("codex") {
		t.Fatal("switch-only before the user set it")
	}
	if err := SetSwitchOnly("codex", true); err != nil {
		t.Fatal(err)
	}
	if !SwitchOnly("codex") {
		t.Fatal("switch-only not kept")
	}
	p, err := Find("codex")
	if err != nil || !p.SwitchOnly {
		t.Fatalf("Find: %+v %v", p, err)
	}
	// out: on to the spare, in Codex's own auth.json
	if to := switched(); to != "spare@example.com" || signedIn() != "r-spare" {
		t.Fatalf("switched to %q, Codex signed in with %q", to, signedIn())
	}
	// the first has room again: Codex stays on the spare
	used["acct-me@example.com"] = 10
	if to := switched(); to != "" || signedIn() != "r-spare" {
		t.Fatalf("moved off the spare to %q, Codex signed in with %q", to, signedIn())
	}
	// the spare spent in turn: on to the first
	used["acct-spare@example.com"] = 99
	if to := switched(); !strings.HasPrefix(to, "me@example.com") || signedIn() != "r-1" {
		t.Fatalf("on to %q, Codex signed in with %q", to, signedIn())
	}
	if !SwitchOnly("codex") {
		t.Fatal("switch-only lost on a switch")
	}

	if err := SetSwitchOnly("codex", false); err != nil || SwitchOnly("codex") {
		t.Fatalf("off: %v, still %v", err, SwitchOnly("codex"))
	}
	// neither the file nor its last good generation reads
	for _, f := range []string{Path(), Path() + ".bak"} {
		if err := os.WriteFile(f, []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !SwitchOnly("codex") {
		t.Error("an unreadable providers.json read as switch-only off")
	}
}

// #1907 (foobra, v0.1.1224 on): "Keep Codex signed in to [the first
// account]" and "Only switch Codex's sign-in" both ticked, the account Codex
// was on at 0% of its five hours left, the other at 100%: Codex stayed on
// the spent one through a restart. Kept on one account, nothing ever moved
// the sign-in, and switch-only sent nothing through the gateway either.
// Switch-only asks for the sign-in to move, so it does, whether kept on the
// first or on an account of the user's choosing; the choice is kept, and
// holds again once switch-only is let go.
func TestSwitchOnlyMovesASignInKeptOnOne(t *testing.T) {
	for _, chosen := range []bool{false, true} {
		t.Run(fmt.Sprint("kept on one chosen ", chosen), func(t *testing.T) {
			home := signIn(t) // me@example.com, acct-1
			rememberLogins(true)
			codexSignIn(t, home, "spare@example.com", "r-spare")
			rememberLogins(true)
			codexSignIn(t, home, "me@example.com", "r-1")
			rememberLogins(true)
			used := map[string]float64{"acct-me@example.com": 100, "acct-spare@example.com": 0}
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]any{"plan_type": "plus", "rate_limit": map[string]any{
					"primary_window": map[string]any{"used_percent": used[r.Header.Get("chatgpt-account-id")], "limit_window_seconds": 18000}}})
			}))
			defer fake.Close()
			old := CodexBase
			CodexBase = fake.URL + "/backend-api/codex"
			t.Cleanup(func() { CodexBase = old })
			switched := func() string {
				t.Helper()
				loginUsageCache.Lock()
				loginUsageCache.m = nil
				loginUsageCache.Unlock()
				to, err := SwitchWhenSpent(context.Background(), "codex")
				if err != nil {
					t.Fatal(err)
				}
				return to
			}
			signedIn := func() string {
				t.Helper()
				var live codexAuth
				readJSON(filepath.Join(home, ".codex", "auth.json"), &live)
				return live.Tokens.RefreshToken
			}
			if err := SetLoginOn("codex", "spare@example.com", true); err != nil {
				t.Fatal(err)
			}
			// the one Codex is signed in to, by the name magpie gives it
			as := ""
			for _, l := range Logins("codex") {
				if l.Active && chosen {
					as = l.User
				}
			}
			if !chosen {
				if err := SetKeepLogin("codex", true); err != nil {
					t.Fatal(err)
				}
			} else if err := SetKeepLoginAs("codex", as); err != nil {
				t.Fatal(err)
			}
			if to := switched(); to != "" || signedIn() != "r-1" {
				t.Fatalf("kept, without switch-only: moved to %q", to)
			}
			if err := SetSwitchOnly("codex", true); err != nil {
				t.Fatal(err)
			}
			if to := switched(); to != "spare@example.com" || signedIn() != "r-spare" {
				t.Fatalf("switch-only, kept on %q: switched to %q, Codex signed in with %q", as, to, signedIn())
			}
			used["acct-me@example.com"] = 10
			if to := switched(); !strings.HasPrefix(to, "me@example.com") || signedIn() != "r-1" {
				t.Fatalf("back to %q, Codex signed in with %q", to, signedIn())
			}
			// the user's choice is still theirs
			if p, _ := Find("codex"); !p.KeepLogin || p.KeepLoginAs != as {
				t.Fatalf("keep login lost: %v %q", p.KeepLogin, p.KeepLoginAs)
			}
			// it can't be ticked anew under switch-only, where it would
			// do nothing
			if err := SetKeepLogin("codex", true); err == nil {
				t.Error("kept on the first under switch-only")
			}
			if err := SetKeepLoginAs("codex", "spare@example.com"); err == nil {
				t.Error("kept on spare under switch-only")
			}
			// let go of switch-only, the kept account holds again
			used["acct-me@example.com"] = 100
			if err := SetSwitchOnly("codex", false); err != nil {
				t.Fatal(err)
			}
			if to := switched(); to != "" || signedIn() != "r-1" {
				t.Fatalf("kept again: moved to %q, Codex signed in with %q", to, signedIn())
			}
		})
	}
}
