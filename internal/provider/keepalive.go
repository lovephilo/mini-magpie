package provider

// Keeping saved accounts signed in. A ChatGPT account saved in magpie but
// not the one Codex is signed in to is refreshed only when it is used or
// its allowance looked at — and one waiting its turn (smart
// routing leaves the accounts whose week resets later for days) could sit
// unused past its refresh token's life, and be found signed out just when
// it's needed. So whichever magpie runs the gateway renews each such
// sign-in about as often as Codex renews its own: every eight days, one
// account an hour, never all of them at once. The account the agent is signed in to is the
// agent's own to refresh, and is left to it.
//
// Plugin sign-ins are renewed by KeepPluginsSignedIn.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// keepAliveEvery is how long a saved sign-in goes before it is renewed:
// Codex's own TOKEN_REFRESH_INTERVAL (codex-rs login/src/auth/manager.rs,
// 8 days). Once a day renewed every idle account eight times as often as
// Codex does, each one in the same hourly look as the others: a burst of
// N refreshes from one address every day (owl on Discord).
const keepAliveEvery = 8 * 24 * time.Hour

// keepAliveAtOnce is how many due sign-ins one look renews; the rest wait
// for the next look, an hour on, so accounts saved together drift apart
// instead of being renewed side by side for good.
const keepAliveAtOnce = 1

// keepAliveRetry is how long a saved sign-in whose renewal failed is left
// before the keep-alive tries it again. Left due, it took the one renewal
// of every hourly look, and the accounts after it never had theirs
// (#4532): they go first meanwhile.
const keepAliveRetry = 6 * time.Hour

// renewFailed is when each saved sign-in's renewal last failed
// (agent/user), for keepAliveRetry; one that went through is taken out.
var renewFailed struct {
	sync.Mutex
	m map[string]time.Time
}

func renewKey(agent, user string) string { return agent + "/" + strings.ToLower(user) }

// renewWaiting says the renewal of agent's user failed less than
// keepAliveRetry before now.
func renewWaiting(agent, user string, now time.Time) bool {
	renewFailed.Lock()
	defer renewFailed.Unlock()
	t, ok := renewFailed.m[renewKey(agent, user)]
	return ok && now.Sub(t) < keepAliveRetry
}

// noteRenewal keeps whether r failed, for renewWaiting.
func noteRenewal(r Renewal) {
	renewFailed.Lock()
	defer renewFailed.Unlock()
	k := renewKey(r.Agent, r.User)
	if r.Err == "" {
		delete(renewFailed.m, k)
		return
	}
	if renewFailed.m == nil {
		renewFailed.m = map[string]time.Time{}
	}
	renewFailed.m[k] = time.Now()
}

// Renewal is what came of renewing one saved account.
type Renewal struct {
	Agent string `json:"agent"`
	User  string `json:"user"`
	// Renewed is false when it wasn't due; Err is why it failed, and Lapsed
	// whether the sign-in is gone (the vendor refused it) or may yet renew.
	Renewed bool   `json:"renewed"`
	Err     string `json:"error,omitempty"`
	Lapsed  bool   `json:"lapsed,omitempty"`
}

// RenewLogins renews saved ChatGPT sign-ins that are due. An interval of
// zero renews every eligible sign-in, including ones that failed recently.
func RenewLogins(ctx context.Context, every time.Duration) []Renewal {
	return renewLogins(ctx, every, 0)
}

// renewLogins is RenewLogins renewing at most atOnce of the due sign-ins
// (0: all of them); a due one past that is left for the next look and
// reported as not renewed, as is one whose renewal failed less than
// keepAliveRetry ago, which doesn't take the look's turn.
func renewLogins(ctx context.Context, every time.Duration, atOnce int) []Renewal {
	if settings.AccountDiscoveryOff() {
		return nil
	}
	rememberLogins(false)
	loginsMu.Lock()
	active, signedIn := liveLogin("codex")
	ls := readLogins()
	loginsMu.Unlock()
	out := []Renewal{}
	tried := 0
	for _, l := range ls {
		if !BuiltinSubscription(l.Agent) || l.AccessOnly || signedIn && strings.EqualFold(active.User, l.User) || leftAlone(l.Agent) {
			continue
		}
		r := Renewal{Agent: l.Agent, User: l.User}
		if every > 0 && (!renewalDue(l, every, time.Now()) || renewWaiting(l.Agent, l.User, time.Now())) || atOnce > 0 && tried >= atOnce {
			out = append(out, r)
			continue
		}
		tried++
		why := ctx
		if every > 0 {
			why = refreshingFor(ctx, codexRefreshScheduled)
		}
		if _, _, err := renewSavedLogin(why, l.Agent, l.User, true); err != nil {
			r.Err = err.Error()
			var refused refreshRefused
			r.Lapsed = errors.As(err, &refused)
		} else {
			r.Renewed = true
		}
		noteRenewal(r)
		out = append(out, r)
	}
	return out
}

// renewalDue says whether a saved sign-in has gone every without being
// renewed — since magpie last renewed it, or since it was last seen in the
// agent's hands, which kept it fresh — or its refresh token is near its end.
func renewalDue(l savedLogin, every time.Duration, now time.Time) bool {
	last := l.Renewed
	if l.Seen.After(last) {
		last = l.Seen
	}
	var a struct {
		LastRefresh time.Time `json:"last_refresh"`
	}
	if json.Unmarshal(l.Auth, &a) == nil && a.LastRefresh.After(last) {
		last = a.LastRefresh
	}
	return now.Sub(last) >= every
}

// KeepLoginsAlive renews a saved sign-in that is due, one a look, a minute
// after it starts and every hour after that — a computer that slept through a day
// catches up within the hour of waking — until ctx ends.
func KeepLoginsAlive(ctx context.Context) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c, cancel := context.WithTimeout(ctx, 2*time.Minute)
		for _, r := range renewLogins(c, keepAliveEvery, keepAliveAtOnce) {
			if r.Err != "" {
				log.Printf("keeping %s account %s signed in: %s", r.Agent, r.User, r.Err)
			}
		}
		cancel()
		t.Reset(time.Hour)
	}
}
