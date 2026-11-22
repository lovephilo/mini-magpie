package provider

// Sign-in alerts notify the user when a ChatGPT or plugin account in use
// needs to sign in again. Each alert is recorded until the account recovers.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SignInAlert is a sign-in to tell the user of. Kind is "lapsed" for an
// account that has to be signed in again, "ending" for one whose sign-in
// ends at EndsAt.
type SignInAlert struct {
	Provider string // the provider's id: the row a click opens
	Name     string
	User     string
	Kind     string
	EndsAt   *time.Time
}

// needsSignIn reports whether an account's lapse requires a new sign-in.
// Plugin accounts are marked lapsed by their own usage readers.
func needsSignIn(isPlugin bool, lapsed string) bool {
	if lapsed == "" {
		return false
	}
	return isPlugin || signInGone.MatchString(lapsed)
}

// SignInNeeded says every account of p in use has to be signed in again,
// as the Providers page shows it (needsSignIn): a model of p is asked of
// none of them, each refused for its sign-in. False when one is usable,
// or none is in use or known.
func (p Provider) SignInNeeded() bool {
	a := p.Account
	if a == nil {
		return false
	}
	agent, isPlugin := a.Agent, false
	if _, ok := PluginOf(p.ID); ok && p.IsPlugin() {
		agent, isPlugin = p.ID, true // its accounts go by the provider's id
	}
	used := false
	for _, l := range Logins(agent) {
		if !l.On && !l.Active {
			continue
		}
		if !needsSignIn(isPlugin, l.Lapsed) {
			return false
		}
		used = true
	}
	return used
}

// signInState is one account as the alerts see it.
type signInState struct {
	Provider, Name, User string
	Gone                 bool
}

// signInStates is every account in use of every subscription switched on:
// whether it has to be signed in again.
func signInStates() []signInState {
	// one look, held: each account's PluginOf and Logins built the
	// plugins' list and every login again, 2.5 MB a look with real
	// accounts, twice every two minutes (the app's alert and the
	// gateway's hooks each look)
	defer Hold()()
	var out []signInState
	for _, p := range Accounts() {
		a := p.Account
		if a == nil || p.Off {
			continue
		}
		agent, isPlugin := a.Agent, false
		if _, ok := PluginOf(p.ID); ok && p.IsPlugin() {
			agent, isPlugin = p.ID, true // its accounts go by the provider's id
		}
		ls := Logins(agent)
		for _, l := range ls {
			if !l.On && !l.Active {
				continue // not in use: nothing is lost while it is signed out
			}
			s := signInState{Provider: p.ID, Name: p.Name, User: l.User, Gone: needsSignIn(isPlugin, l.Lapsed)}
			out = append(out, s)
		}
	}
	return out
}

// dueSignIns is what the accounts ss call for, the marks in marks brought
// up to date: an account that has to be signed in again, once until it is
// usable again. An account not listed now (its plugin not started yet) keeps its
// marks a while, so it isn't told of again when it is.
func dueSignIns(ss []signInState, marks map[string]alertMark, now time.Time) []SignInAlert {
	var out []SignInAlert
	seen := map[string]bool{}
	for _, s := range ss {
		gone := s.Provider + "|" + strings.ToLower(s.User) + "|gone"
		seen[gone] = true
		if !s.Gone {
			delete(marks, gone)
		} else if _, ok := marks[gone]; !ok {
			marks[gone] = alertMark{At: now}
			out = append(out, SignInAlert{Provider: s.Provider, Name: s.Name, User: s.User, Kind: "lapsed"})
		}
	}
	for k, m := range marks {
		if !seen[k] && now.Sub(m.At) > alertKeep {
			delete(marks, k)
		}
	}
	return out
}

func signInAlertPath() string { return filepath.Join(filepath.Dir(Path()), "signin-alerts.json") }

// signInAlertMu keeps the file to one writer in this magpie.
var signInAlertMu sync.Mutex

// checkSignIns says what the accounts ss call for, keeping the marks in
// path.
func checkSignIns(path string, ss []signInState, now time.Time) []SignInAlert {
	signInAlertMu.Lock()
	defer signInAlertMu.Unlock()
	marks := map[string]alertMark{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &marks) != nil {
			// unknown, not empty: a mark lost would say every lapse again
			return nil
		}
	} else if !os.IsNotExist(err) {
		return nil
	}
	before, _ := json.Marshal(marks)
	out := dueSignIns(ss, marks, now)
	if after, _ := json.Marshal(marks); string(after) != string(before) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		writePrivate(path, append(after, '\n'))
	}
	return out
}

// signInAlertEvery is how often the accounts are looked at: a mark is set
// as a request is refused, so this reads magpie's own files, asking no
// vendor.
const signInAlertEvery = 2 * time.Minute

// WatchSignIns hands send each sign-in alert due, a minute after it starts
// and every signInAlertEvery after, until ctx ends.
func WatchSignIns(ctx context.Context, send func(SignInAlert)) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, a := range checkSignIns(signInAlertPath(), signInStates(), time.Now()) {
			log.Printf("sign-in alert: %s %s %s", a.Kind, a.Name, a.User)
			send(a)
		}
		t.Reset(signInAlertEvery)
	}
}

// SignInHooksPath keeps what the gateway's request hooks were told, apart
// from the app's notifications' marks (signInAlertPath): the magpie
// serving the gateway tells its hooks, and the app the user, each once.
func SignInHooksPath() string { return filepath.Join(filepath.Dir(Path()), "signin-hooks.json") }

// SignInAlertsAt is one look at the accounts: the sign-in alerts due, as
// WatchSignIns tells them, with what was told kept in path.
func SignInAlertsAt(path string) []SignInAlert {
	return checkSignIns(path, signInStates(), time.Now())
}
