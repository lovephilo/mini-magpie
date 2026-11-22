package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A reply that reports an exhausted account triggers an allowance recheck
// for the active account, at most once per codexRecheckEvery and only
// while the background polling loop is running.
func TestCodexMayBeUsedUpReadsAtOnce(t *testing.T) {
	signIn(t) // me@example.com, active
	rememberLogins(true)
	reads := make(chan string, 8)
	oldRead, oldEvery := codexReadNow, codexRecheckEvery
	codexReadNow = func(user string) { reads <- user }
	t.Cleanup(func() {
		codexReadNow, codexRecheckEvery = oldRead, oldEvery
		codexLiveChecks.Store(0)
		codexRecheck.Lock()
		codexRecheck.at = time.Time{}
		codexRecheck.Unlock()
	})
	none := func(when string) {
		t.Helper()
		select {
		case u := <-reads:
			t.Fatalf("%s: read %q", when, u)
		case <-time.After(50 * time.Millisecond):
		}
	}
	read := func(when string) {
		t.Helper()
		select {
		case u := <-reads:
			if u != "me@example.com" {
				t.Fatalf("%s: read %q", when, u)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: not read", when)
		}
	}
	full := []CodexLimit{{Used: 100, Span: 5 * time.Hour}}

	NoteCodexLimits("codex", "me@example.com", full)
	none("live checks off")

	codexLiveChecks.Store(1)
	NoteCodexLimits("codex", "me@example.com", []CodexLimit{{Used: 99, Span: 5 * time.Hour}})
	none("a window with room")
	NoteCodexLimits("codex", "other@example.com", full)
	none("an account Codex isn't on")
	NoteCodexLimits("codex", "me@example.com", full)
	read("a window full")
	CodexMayBeUsedUp("me@example.com")
	none("again at once")

	codexRecheckEvery = 0
	CodexMayBeUsedUp("ME@example.com")
	read("usage_limit_reached")
}

// A recheck triggered by an upstream reply switches away from the spent
// account as soon as another account has room.
func TestCodexReadNowSwitchesAtOnce(t *testing.T) {
	home := signIn(t) // me@example.com, acct-1
	rememberLogins(true)
	codexSignIn(t, home, "new@example.com", "r-new") // signed in to now
	rememberLogins(true)
	used := map[string]float64{"acct-new@example.com": 100, "acct-1": 20}
	reset := time.Now().Add(3 * time.Hour).Unix()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"plan_type": "plus", "rate_limit": map[string]any{
			"allowed":        used[r.Header.Get("chatgpt-account-id")] < 100,
			"primary_window": map[string]any{"used_percent": used[r.Header.Get("chatgpt-account-id")], "limit_window_seconds": 18000, "reset_at": reset}}})
	}))
	defer fake.Close()
	old := CodexBase
	CodexBase = fake.URL + "/backend-api/codex"
	t.Cleanup(func() { CodexBase = old })
	if err := SetLoginOn("codex", "me@example.com", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { codexWasUsedUp.Store(false) })
	codexReadNow("new@example.com")
	for _, l := range Logins("codex") {
		if l.Active && !strings.EqualFold(l.User, "me@example.com") {
			t.Fatalf("out, with me@example.com at 20%%: Codex left on %s", l.User)
		}
	}
}
