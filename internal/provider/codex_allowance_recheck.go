package provider

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// codexLiveChecks counts the running loops that keep Codex on an account
// with room (KeepOnAnAccountWithRoom) past their first reading: while one
// does, a reply that says Codex's account is out has it read again at
// once (CodexMayBeUsedUp). A test's gateway, gone within the minute
// before that first reading, never turns it on, so tests never ask the
// vendor.
var codexLiveChecks atomic.Int32

// codexRecheckEvery is the least time between two such readings.
var codexRecheckEvery = 20 * time.Second

var codexRecheck struct {
	sync.Mutex
	at time.Time
}

// codexReadNow refreshes the active account's allowance and applies the
// same account switching rules as the scheduled poll. A var for tests.
var codexReadNow = func(user string) {
	StaleAllowance("codex", user)
	// what the sync last went by, before this read changes it
	known := CodexUsedUpKnown()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := SwitchWhenSpent(ctx, "codex"); err != nil {
		log.Printf("codex: switching to an account with room: %v", err)
	}
	noteCodexUsedUp(known, CodexUsedUp(ctx))
}

// CodexMayBeUsedUp is a reply's word that user's ChatGPT account may be
// out (usage_limit_reached, or a window heard at 100%): for the account
// Codex is signed in to, its allowance is read again at once, at most
// every codexRecheckEvery, and a change told as the five-minute look tells
// it (noteCodexUsedUp).
func CodexMayBeUsedUp(user string) {
	if codexLiveChecks.Load() <= 0 || user == "" {
		return
	}
	active := ""
	for _, l := range Logins("codex") {
		if l.Active && strings.EqualFold(l.User, user) {
			active = l.User
		}
	}
	if active == "" {
		return
	}
	c := &codexRecheck
	c.Lock()
	if time.Since(c.at) < codexRecheckEvery {
		c.Unlock()
		return
	}
	c.at = time.Now()
	c.Unlock()
	go codexReadNow(active)
}
