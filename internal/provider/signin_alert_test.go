package provider

import (
	"path/filepath"
	"testing"
	"time"
)

// signInAlertsOf is what a look at the accounts calls for now, the marks
// kept in path.
func signInAlertsOf(t *testing.T, path string, now time.Time) []SignInAlert {
	t.Helper()
	forgetAccountCaches()
	return checkSignIns(path, signInStates(), now)
}

// ChatGPT accounts in use are reported once when their sign-in lapses,
// and can be reported after recovery. Accounts left off produce no alert.
func TestChatGPTSignInAlerts(t *testing.T) {
	home := signIn(t)
	rememberLogins(true)
	const user = "me@example.com"
	codexSignIn(t, home, "work@example.com", "r-work")
	rememberLogins(true)
	set := func(on bool, lapsed string) {
		t.Helper()
		ls := readLogins()
		for i := range ls {
			if ls[i].User == user {
				ls[i].Lapsed, ls[i].On = lapsed, on
			}
		}
		if err := writeLogins(ls); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "signin-alerts.json")
	now := time.Now()
	check := func(n int) {
		t.Helper()
		got := signInAlertsOf(t, path, now)
		if len(got) != n || n > 0 && (got[0].Kind != "lapsed" || got[0].Provider != "codex" || got[0].User != user || got[0].Name == "") {
			t.Fatalf("alerts: %+v, want %d", got, n)
		}
		now = now.Add(time.Minute)
	}
	lapsed := revokedText(user)
	set(false, lapsed)
	check(0)
	set(true, lapsed)
	check(1)
	check(0)
	set(true, "")
	check(0)
	set(true, lapsed)
	check(1)
}

// Every subscription whose row says Sign in again is told of, as the
// Providers page decides it: a Claude, Copilot or plugin account's mark,
// and a built-in's that says its sign-in is gone. A failure of the moment
// is not.
func TestSignInGoneAsThePageSaysIt(t *testing.T) {
	for _, c := range []struct {
		plugin bool
		lapsed string
		want   bool
	}{
		{true, "Cursor refused this sign-in", true},
		{false, revokedText("a@example.com"), true},
		{false, "a@example.com's sign-in has expired — add the account again to use it", true},
		{false, "usage read failed: HTTP 502", false},
		{false, "", false},
	} {
		if got := needsSignIn(c.plugin, c.lapsed); got != c.want {
			t.Errorf("needsSignIn(%v, %q) = %v", c.plugin, c.lapsed, got)
		}
	}
}

// The marks: one alert per account and kind, cleared when the account is
// usable again; an account not listed keeps its marks a while, so a plugin
// not started yet isn't told of again when it is.
func TestDueSignIns(t *testing.T) {
	now := time.Now()
	marks := map[string]alertMark{}
	gone := []signInState{{Provider: "cursor", Name: "Cursor", User: "U@x", Gone: true}, {Provider: "codex", Name: "Codex", User: "b"}}
	if got := dueSignIns(gone, marks, now); len(got) != 1 || got[0].Provider != "cursor" {
		t.Fatalf("first look: %+v", got)
	}
	if got := dueSignIns(nil, marks, now.Add(time.Hour)); len(got) != 0 || len(marks) != 1 {
		t.Fatalf("not listed: %+v, marks %v", got, marks)
	}
	if got := dueSignIns(gone, marks, now.Add(2*time.Hour)); len(got) != 0 {
		t.Fatalf("told again after a look it wasn't listed in: %+v", got)
	}
	if dueSignIns(nil, marks, now.Add(alertKeep+3*time.Hour)); len(marks) != 0 {
		t.Fatalf("a mark kept past alertKeep: %v", marks)
	}
}

// A look at the accounts builds the plugins' list once, not once for each
// account (PluginOf) and again for the list of accounts: it ran twice
// every two minutes, all day.
func TestSignInLookBuildsPluginsOnce(t *testing.T) {
	signIn(t)
	rememberLogins(true)
	forgetAccountCaches()
	before := pluginsBuilt.Load()
	if len(signInStates()) == 0 {
		t.Fatal("no account looked at")
	}
	if n := pluginsBuilt.Load() - before; n != 1 {
		t.Errorf("the plugins' list built %d times in one look, want 1", n)
	}
}
