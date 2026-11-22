package provider

import (
	"testing"
	"time"
)

// The active ChatGPT account is polled more often when it approaches or
// reaches its allowance limit.
func TestCodexLookEvery(t *testing.T) {
	signIn(t) // me@example.com, active
	rememberLogins(true)
	at := func(used float64, held bool) map[string]SubscriptionQuota {
		return map[string]SubscriptionQuota{"me@example.com": {Held: held, Windows: []QuotaWindow{{Name: "5h", Used: 20}, {Name: "week", Used: used}}}}
	}
	if got := codexLookEvery(at(50, false)); got != loginSwitchEvery {
		t.Fatalf("half used: %v", got)
	}
	if got := codexLookEvery(at(91, false)); got != codexNearOutEvery {
		t.Fatalf("near out: %v", got)
	}
	if got := codexLookEvery(at(0, true)); got != codexNearOutEvery {
		t.Fatalf("out: %v", got)
	}
	if got := codexLookEvery(map[string]SubscriptionQuota{"other@example.com": {Held: true}}); got != loginSwitchEvery {
		t.Fatalf("another account out: %v", got)
	}
	if got := codexLookEvery(map[string]SubscriptionQuota{"me@example.com": {Held: true, Error: "x"}}); got != loginSwitchEvery {
		t.Fatalf("a failed read: %v", got)
	}
}

// TestCodexIdleLooksLess: while Codex has written no session in
// codexIdleAfter, an account not near out is read every
// codexIdleLookEvery, not loginSwitchEvery; near out it is still read
// every codexNearOutEvery; and a session written again makes the next
// full look read it at once.
func TestCodexIdleLooksLess(t *testing.T) {
	old := codexIdle
	t.Cleanup(func() { codexIdle = old })
	idle := true
	codexIdle = func(time.Time) bool { return idle }
	now := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)

	if got, was := codexEveryAt(loginSwitchEvery, now); got != codexIdleLookEvery || !was {
		t.Fatalf("idle, not near out: %v %v, want %v true", got, was, codexIdleLookEvery)
	}
	if got, was := codexEveryAt(codexNearOutEvery, now); got != codexNearOutEvery || was {
		t.Fatalf("idle, near out: %v %v, want %v false", got, was, codexNearOutEvery)
	}
	next := now.Add(codexIdleLookEvery)
	if codexDue(now.Add(loginSwitchEvery), next, true) {
		t.Fatal("idle still: read again before codexIdleLookEvery")
	}
	if !codexDue(next, next, true) {
		t.Fatal("not read at codexIdleLookEvery")
	}

	idle = false
	if got, was := codexEveryAt(loginSwitchEvery, now); got != loginSwitchEvery || was {
		t.Fatalf("in use: %v %v, want %v false", got, was, loginSwitchEvery)
	}
	if !codexDue(now.Add(loginSwitchEvery), next, true) {
		t.Fatal("a session written again doesn't have the next look read the account")
	}
	if codexDue(now.Add(time.Minute), now.Add(loginSwitchEvery), false) {
		t.Fatal("in use: read before its loginSwitchEvery")
	}
}

// TestCodexIdleUnreadableIsInUse: a sessions folder that can't be read
// counts as written, so the account is read every loginSwitchEvery.
func TestCodexIdleUnreadableIsInUse(t *testing.T) {
	old := codexSessionsQuiet
	t.Cleanup(func() { codexSessionsQuiet = old })
	codexSessionsQuiet = func(string, time.Time, time.Duration) bool { return false }
	if got, was := codexEveryAt(loginSwitchEvery, time.Now()); got != loginSwitchEvery || was {
		t.Fatalf("%v %v, want %v false", got, was, loginSwitchEvery)
	}
}
