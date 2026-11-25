package codex

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// ResetLead returns how long before expiry an expiring reset is spent.
func ResetLead() time.Duration {
	return settings.Shared().ResetLead()
}

// ResetExpiryNear returns the polling horizon before expiry where accounts are
// checked every ResetExpiryClose.
func ResetExpiryNear(lead time.Duration) time.Duration {
	return max(time.Hour, lead+30*time.Minute)
}

// Expiring reset polling cadence and timeouts.
var (
	ResetExpiryClose         = 5 * time.Minute
	ResetExpiryWatch         = 30 * time.Minute
	ResetExpiryFar           = 6 * time.Hour
	ResetExpiryRetry         = time.Minute
	ResetExpiryLast          = 15 * time.Minute
	ExpiringResetDetailsWait = 30 * time.Second
)

// ErrResetsUntilUnread signals that an account holds resets whose expiry could
// not be read.
var ErrResetsUntilUnread = errors.New("couldn't read when its resets run out")

// ExpiringResets schedules checks and spends for expiring Codex reset credits.
type ExpiringResets struct {
	sync.Mutex
	Next  map[string]time.Time
	Until map[string]time.Time
	Pass  map[string]bool
}

// DefaultExpiring is the process-wide expiring reset scheduler.
var DefaultExpiring = ExpiringResets{
	Next:  map[string]time.Time{},
	Until: map[string]time.Time{},
}

// Check checks user at wall-clock time now and spends one expiring reset when
// due.
func (e *ExpiringResets) Check(
	user string,
	now time.Time,
	look func() ([]Window, *ResetCredits, bool, time.Time, error),
	spend func() (ResetOutcome, error),
) (ResetOutcome, error) {
	key := strings.ToLower(user)
	now = now.Round(0)
	e.Lock()
	defer e.Unlock()
	if e.Next == nil {
		e.Next = map[string]time.Time{}
	}
	if e.Until == nil {
		e.Until = map[string]time.Time{}
	}
	if e.Pass == nil {
		e.Pass = map[string]bool{}
	}
	e.Pass[key] = true
	if now.Before(e.Next[key]) {
		return ResetOutcome{}, nil
	}
	windows, resets, stopped, back, err := look()
	if err == nil && resets != nil && resets.Count > 0 && resets.UntilUnread {
		err = ErrResetsUntilUnread
	}
	if err != nil {
		e.Next[key] = now.Add(ResetExpiryWatch)
		if u, ok := e.Until[key]; ok {
			e.Next[key] = RetryResetLook(u, now)
		}
		return ResetOutcome{}, err
	}
	if resets == nil || resets.Count <= 0 || resets.Until == nil {
		delete(e.Until, key)
		e.Next[key] = now.Add(ResetExpiryFar)
		return ResetOutcome{}, nil
	}
	until := resets.Until.Round(0)
	e.Until[key] = until
	if !until.After(now) {
		e.Next[key] = now.Add(ResetExpiryClose)
		return ResetOutcome{}, nil
	}
	at := ExpiringResetSpent(until, now, stopped, back)
	if at.After(now) || !WindowsUsed(windows) {
		e.Next[key] = NextResetLook(until, now)
		return ResetOutcome{}, nil
	}
	out, err := spend()
	if err != nil {
		e.Next[key] = RetryResetLook(until, now)
		return out, err
	}
	if out.Code != "reset" {
		e.Next[key] = NextResetLook(until, now)
		return out, err
	}
	e.Next[key] = now.Add(ResetExpiryClose)
	return out, nil
}

// NextResetLook returns the next poll timestamp for a reset expiring at until.
func NextResetLook(until, now time.Time) time.Time {
	lead := ResetLead()
	if near := until.Add(-ResetExpiryNear(lead)); near.After(now) {
		return minTime(now.Add(ResetExpiryWatch), near)
	}
	next := now.Add(ResetExpiryClose)
	if at := until.Add(-lead); at.After(now) {
		return minTime(next, at)
	}
	return next
}

// RetryResetLook returns the retry timestamp after a failed read or spend.
func RetryResetLook(until, now time.Time) time.Time {
	if !until.Add(-ResetLead()).After(now) && until.Sub(now) <= ResetExpiryLast {
		return now.Add(ResetExpiryRetry)
	}
	return NextResetLook(until, now)
}

// Wake returns how long KeepResetsFromRunningOut should sleep after a pass.
func (e *ExpiringResets) Wake(now time.Time) time.Duration {
	now = now.Round(0)
	e.Lock()
	defer e.Unlock()
	d := ResetExpiryClose
	for key := range e.Pass {
		d = min(d, e.Next[key].Sub(now))
	}
	clear(e.Pass)
	return max(d, time.Second)
}

// ExpiringResetSpent returns when an expiring reset will be auto-spent.
func ExpiringResetSpent(until, now time.Time, stopped bool, back time.Time) time.Time {
	if !until.After(now) {
		return time.Time{}
	}
	at := until.Add(-ResetLead())
	if !at.After(now) || stopped && (back.IsZero() || !back.Before(at)) {
		return now
	}
	return at
}

// ResetRunsOut returns the expiry time of a reset that will be auto-spent, or zero.
func ResetRunsOut(agent, user string, windows []Window, resets *ResetCredits) time.Time {
	if resets == nil || resets.Count <= 0 || resets.Until == nil || !WindowsUsed(windows) || !AutoResetsExpiring(agent, user) {
		return time.Time{}
	}
	return *resets.Until
}

// WindowsUsed reports whether any non-aside window has Used > 0.
func WindowsUsed(windows []Window) bool {
	for _, w := range windows {
		if !w.Aside && w.Used > 0 {
			return true
		}
	}
	return false
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// SpendExpiringNow reports whether the soonest credit in resets is due to be
// spent at now, returning its credit ID (or "" if Each length != Count).
func SpendExpiringNow(windows []Window, resets *ResetCredits, now time.Time, stopped bool, back time.Time) (credit string, ok bool) {
	if resets == nil || resets.Count <= 0 || resets.Until == nil || !WindowsUsed(windows) {
		return "", false
	}
	at := ExpiringResetSpent(resets.Until.Round(0), now, stopped, back)
	if at.IsZero() || at.After(now) {
		return "", false
	}
	if len(resets.Each) == resets.Count {
		credit = resets.Each[0].ID
	}
	return credit, true
}

// StillExpiringSlot overrides the re-check before spending an expiring reset (tests).
var StillExpiringSlot hook.Slot[func(ctx context.Context, who string) (credit string, ok bool)]

// SetStillExpiring installs a test override for the pre-spend expiry recheck.
func SetStillExpiring(fn func(ctx context.Context, who string) (credit string, ok bool)) (restore func()) {
	return StillExpiringSlot.Set(fn)
}

// SpendExpiring runs one pass over settings.CodexAutoReset accounts using
// injected account-window and reset-spend callbacks.
func SpendExpiring(
	ctx context.Context,
	leftAlone bool,
	readAccount func(ctx context.Context, user string) (who string, windows []Window, resets *ResetCredits, stopped bool, back time.Time, err error),
	spendReset func(ctx context.Context, who, credit, why string) (ResetOutcome, error),
) {
	if leftAlone {
		return
	}
	for _, user := range settings.Load().CodexAutoReset {
		if ctx.Err() != nil {
			return
		}
		if _, exp := AutoResetWhen(user); !exp {
			continue
		}
		ctx := WithResetDetailsWait(ctx, ExpiringResetDetailsWait)
		var who string
		out, err := DefaultExpiring.Check(user, time.Now(), func() ([]Window, *ResetCredits, bool, time.Time, error) {
			var windows []Window
			var resets *ResetCredits
			var stopped bool
			var back time.Time
			var err error
			who, windows, resets, stopped, back, err = readAccount(ctx, user)
			return windows, resets, stopped, back, err
		}, func() (ResetOutcome, error) {
			DefaultAutoReset.Lock()
			defer DefaultAutoReset.Unlock()
			var credit string
			var ok bool
			if fn, set := StillExpiringSlot.Get(); set {
				credit, ok = fn(ctx, who)
			} else {
				_, windows, resets, stopped, back, err := readAccount(ctx, who)
				if err == nil {
					credit, ok = SpendExpiringNow(windows, resets, time.Now(), stopped, back)
				}
			}
			if !ok {
				return ResetOutcome{}, nil
			}
			return spendReset(ctx, who, credit, ResetUsedExpiring)
		})
		switch {
		case err != nil:
			log.Printf("codex reset about to run out: %s: %v", user, err)
		case out.Code != "":
			log.Printf("codex reset about to run out: %s used it: %s", user, out.Text())
		}
	}
}

// KeepResetsFromRunningOut periodically invokes pass until ctx ends.
func KeepResetsFromRunningOut(ctx context.Context, pass func(context.Context)) {
	t := time.NewTimer(3 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c, cancel := context.WithTimeout(ctx, 2*time.Minute)
		pass(c)
		cancel()
		t.Reset(DefaultExpiring.Wake(time.Now()))
	}
}
