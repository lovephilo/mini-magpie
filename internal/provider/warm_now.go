package provider

// Warm up now sends the same request as scheduled warm-up to the chosen
// ChatGPT account and reports the result.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// warmNowWait is how long Warm up now waits on its request, as long as
// the scheduled warm-up gives one look.
const warmNowWait = 2 * time.Minute

// WarmNow sends one ChatGPT account a warm-up and invalidates its cached
// allowance so the next read sees the new window.
func WarmNow(ctx context.Context, agent, user string) error {
	if !BuiltinSubscription(agent) {
		return fmt.Errorf("%q has no warm-up", agent)
	}
	ls := Logins(agent)
	i := slices.IndexFunc(ls, func(l Login) bool { return strings.EqualFold(l.User, user) })
	if user == "" || i < 0 {
		return fmt.Errorf("no ChatGPT account %q", user)
	}
	if ls[i].Lapsed != "" {
		// as the scheduled warm-up leaves it out (codexWarmUsage)
		return fmt.Errorf("%s needs signing in again: %s", ls[i].User, ls[i].Lapsed)
	}
	ctx, cancel := context.WithTimeout(ctx, warmNowWait)
	defer cancel()
	if err := warmCodexLogin(ctx, ls[i].User); err != nil {
		return err
	}
	StaleAllowance(agent, ls[i].User)
	return nil
}

// WarmAllResult is what Warm up all came to for one account: Skip says why
// it was left alone ("off" or "running"), Err why its warm-up failed or
// couldn't be sent; both empty, it was warmed.
type WarmAllResult struct {
	User string `json:"user"`
	Skip string `json:"skip,omitempty"`
	Err  string `json:"error,omitempty"`
}

// warmAllAtOnce limits concurrent warm-up requests.
const warmAllAtOnce = 3

// WarmAll warms several ChatGPT accounts at once. It sends the
// warm-up to every account in use (the one the agent is on, or one turned
// on beside it) whose windows aren't all running already, as the cached
// reads the Usage page shares tell them. An account turned off or paused,
// and one already in its windows, are left alone and listed with why; one
// whose sign-in lapsed is sent nothing and failed, as Warm up now has it.
func WarmAll(ctx context.Context, agent string) ([]WarmAllResult, error) {
	if !BuiltinSubscription(agent) {
		return nil, fmt.Errorf("%q has no warm-up", agent)
	}
	ls := Logins(agent)
	if len(ls) == 0 {
		return nil, fmt.Errorf("no ChatGPT account to warm up")
	}
	usage := LoginUsage(ctx, agent)
	return warmAll(ctx, ls, usage, time.Now(), func(ctx context.Context, user string) error { return WarmNow(ctx, agent, user) }), nil
}

// warmAll is WarmAll on ls read as usage at now, each warm-up sent by send.
func warmAll(ctx context.Context, ls []Login, usage map[string]SubscriptionQuota, now time.Time, send func(context.Context, string) error) []WarmAllResult {
	var out []WarmAllResult
	var due []int
	for _, l := range ls {
		if l.User == "" || slices.ContainsFunc(out, func(r WarmAllResult) bool { return strings.EqualFold(r.User, l.User) }) {
			continue
		}
		r := WarmAllResult{User: l.User}
		switch {
		case l.Lapsed != "":
			// as Warm up now says of it
			r.Err = "needs signing in again: " + l.Lapsed
		case !l.Active && !l.On || l.Paused:
			r.Skip = "off"
		case windowsRunning(usage[l.User], now):
			r.Skip = "running"
		default:
			due = append(due, len(out))
		}
		out = append(out, r)
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, warmAllAtOnce)
	for _, i := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if err := send(ctx, out[i].User); err != nil {
				out[i].Err = err.Error()
			}
		}()
	}
	wg.Wait()
	return out
}

// windowsRunning says whether every one of q's own windows with a span is
// running as of now, so a warm-up would start none: false when none is
// known, as for an account never read.
func windowsRunning(q SubscriptionQuota, now time.Time) bool {
	n := 0
	for _, w := range q.Windows {
		if w.Span <= 0 || w.Aside || w.Text || w.Model != "" || w.Lane != "" {
			continue
		}
		if idle(asOf(w, now), now) {
			return false
		}
		n++
	}
	return n > 0
}
