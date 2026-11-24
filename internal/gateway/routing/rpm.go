package routing

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A provider's MaxRPM (coeo91 on Discord: OpenRouter's free models take 20
// requests a minute, which a limit at once of 1 doesn't keep to) is how
// many requests each of its keys or accounts — a candidate's who(), as for
// MaxConcurrency — sends the vendor in any 60 seconds. Every request that
// goes out counts: each try of the forward loop (a retry, the next key or
// account, a fallback), each request a try makes on the way (a second ask
// after the vendor refused a beta or a shape), and the gateway's own asks
// of the provider (count_tokens, System One's decisions, embeddings,
// drawing, video and search). One more waits until the oldest of the
// minute is a minute old: in the order they came, and never longer than
// rpmWait (2 minutes, or the provider's QueueWait when that is shorter).
// One that would wait longer is turned away at once with a 429 whose
// Retry-After is when it could go; one whose agent goes away while it
// waits gives its place back and is never sent.
//
// A try waits for room in the minute after it has its slot at once
// (concurrency.go), right before it is sent, so the time the minute counts
// is when it really goes. Like a full lane, a key or account with no room
// in the minute gives way to another of its provider's, or of its routing
// group, that has room now (laneMate).
//
// The count is kept as each request's time to go, past and to come: room
// is there when fewer than the limit fall in the last minute, and else the
// next goes a minute after the limit-th from the end. Times only grow, so
// the list stays in order; one taken back (its agent gone) only leaves
// more room. Nothing waits while holding rpms.mu.

var (
	rpmWindowNS  atomic.Int64
	rpmSlackNS   atomic.Int64
	rpmLongestNS atomic.Int64
	rpmNowSlot   hook.Slot[func() time.Time]
	rpmTimerSlot hook.Slot[func(time.Duration) (<-chan time.Time, func() bool)]
)

func init() {
	rpmWindowNS.Store(int64(time.Minute))
	rpmSlackNS.Store(int64(time.Second))
	rpmLongestNS.Store(int64(2 * time.Minute))
}

// SetRPMWindow overrides the rolling RPM window (for tests) and returns a
// restore function.
func SetRPMWindow(d time.Duration) func() {
	prev := rpmWindowNS.Swap(int64(d))
	return func() { rpmWindowNS.Store(prev) }
}

// SetRPMSlack overrides the RPM slack added to the rolling window (for tests)
// and returns a restore function.
func SetRPMSlack(d time.Duration) func() {
	prev := rpmSlackNS.Swap(int64(d))
	return func() { rpmSlackNS.Store(prev) }
}

// SetRPMLongest overrides the maximum wait for an RPM slot (for tests) and
// returns a restore function.
func SetRPMLongest(d time.Duration) func() {
	prev := rpmLongestNS.Swap(int64(d))
	return func() { rpmLongestNS.Store(prev) }
}

// SetRPMClock overrides the clock and timer used by RPMS (for tests) and
// returns a restore function.
func SetRPMClock(now func() time.Time, timer func(time.Duration) (<-chan time.Time, func() bool)) func() {
	r1 := rpmNowSlot.Set(now)
	r2 := rpmTimerSlot.Set(timer)
	return func() {
		r2()
		r1()
	}
}

func rpmNow() time.Time {
	if fn, ok := rpmNowSlot.Get(); ok && fn != nil {
		return fn()
	}
	return time.Now()
}

func rpmTimer(d time.Duration) (<-chan time.Time, func() bool) {
	if fn, ok := rpmTimerSlot.Get(); ok && fn != nil {
		return fn(d)
	}
	t := time.NewTimer(d)
	return t.C, t.Stop
}

// RPMWindow returns the configured rolling RPM window.
func RPMWindow() time.Duration { return time.Duration(rpmWindowNS.Load()) }

// RPMSlack returns the configured RPM slack added to the rolling window.
func RPMSlack() time.Duration { return time.Duration(rpmSlackNS.Load()) }

// RPMSpan is how long a request counted stays counted.
func RPMSpan() time.Duration {
	return RPMWindow() + RPMSlack()
}

// RPMS tracks the rolling-minute request timestamps of each key or account
// with a MaxRPM.
type RPMS struct {
	mu sync.Mutex
	m  map[string][]time.Time
}

// ErrRPM turns a request away that would wait longer than it may for room
// in the minute: After is how long until it could go.
type ErrRPM struct {
	Limit int
	After time.Duration
	Wait  time.Duration
}

func (e *ErrRPM) Error() string {
	return fmt.Sprintf("%d requests a minute is its limit, and the next could go in %.0fs, longer than a request waits (%.0fs)", e.Limit, math.Ceil(e.After.Seconds()), e.Wait.Seconds())
}

// RetryAfter is e's Retry-After, in whole seconds, at least 1.
func (e *ErrRPM) RetryAfter() string {
	return fmt.Sprint(max(int(math.Ceil(e.After.Seconds())), 1))
}

// RPMWait is how long a request to p waits for room in the minute at most.
func RPMWait(p provider.Provider) time.Duration {
	longest := time.Duration(rpmLongestNS.Load())
	if w := time.Duration(p.QueueWait) * time.Second; w > 0 && w < longest {
		return w
	}
	return longest
}

// prune drops who's times a minute (and slack) old or older, at now.
func (l *RPMS) prune(who string, now time.Time) []time.Time {
	ts := l.m[who]
	i := 0
	span := RPMSpan()
	for i < len(ts) && !ts[i].After(now.Add(-span)) {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.m, who)
		return nil
	}
	l.m[who] = ts
	return ts
}

// Reserve takes who's next time to go, at most longest from now (0: no
// bound): now when the minute has room, else a minute (and slack) after
// the limit-th from the end.
func (l *RPMS) Reserve(who string, limit int, longest time.Duration, now time.Time) (time.Time, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string][]time.Time{}
	}
	ts := l.prune(who, now)
	at := now
	if len(ts) >= limit {
		at = ts[len(ts)-limit].Add(RPMSpan())
	}
	if d := at.Sub(now); longest > 0 && d > longest {
		return time.Time{}, &ErrRPM{Limit: limit, After: d, Wait: longest}
	}
	l.m[who] = append(ts, at)
	return at, nil
}

// GiveBack takes back a time to go that wasn't used, its agent gone.
func (l *RPMS) GiveBack(who string, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := l.m[who]
	for i := len(ts) - 1; i >= 0; i-- {
		if ts[i].Equal(at) {
			l.m[who] = append(ts[:i:i], ts[i+1:]...)
			break
		}
	}
	if len(l.m[who]) == 0 {
		delete(l.m, who)
	}
}

// Wait waits for room in who's minute and counts the request in it. It
// answers how long it waited, and an *ErrRPM, with nothing counted, when
// the wait would be longer than longest, or ctx's error when ctx ended
// first, its time given back. A limit of 0 counts nothing. If onPhase is
// non-nil, it is called when waiting begins and its returned function is
// deferred until the wait ends.
func (l *RPMS) Wait(ctx context.Context, who string, limit int, longest time.Duration, onPhase func(context.Context, string) func()) (time.Duration, error) {
	if limit <= 0 {
		return 0, nil
	}
	now := rpmNow()
	at, err := l.Reserve(who, limit, longest, now)
	if err != nil {
		return 0, err
	}
	d := at.Sub(now)
	if d <= 0 {
		return 0, nil
	}
	if onPhase != nil {
		defer onPhase(ctx, "rpm")()
	}
	c, stop := rpmTimer(d)
	defer stop()
	select {
	case <-c:
		return d, nil
	case <-ctx.Done():
		// the wait ends before its place is given back, so once the place
		// is back nothing is left to send it
		stop()
		l.GiveBack(who, at)
		return rpmNow().Sub(now), ctx.Err()
	}
}

// Free says whether a request for who would go at once: no limit, or room
// in its minute.
func (l *RPMS) Free(who string, limit int) bool {
	if limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		return true
	}
	return len(l.prune(who, rpmNow())) < limit
}

// Used is how many requests of who's are counted in its minute now, to go
// or gone.
func (l *RPMS) Used(who string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		return 0
	}
	return len(l.prune(who, rpmNow()))
}
