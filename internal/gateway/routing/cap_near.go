package routing

// Near its cap, one turn at a time (dyzdyz010 on Discord: capped at 90%,
// used to 100%). Routing holds a capped account by its last reading, and
// turns sent together were each planned on the same one: an account a
// point under its cap took every one of them, and went as far past it as
// they used between them. Within nearCapPoints of a usage cap set on it,
// an account takes one turn at a time. A turn that finds it busy goes to
// the next account or member when there is one, the account kept behind
// them; else it waits for the turn before it. Once its turn comes it is
// held by what is known then: the reading the reply before it left
// (Codex's codex.rate_limits, Claude's rate_limit_event), or, when that
// reply told nothing, the usage read again now (at most carefulWait).
//
// A reply tells the usage as its turn begins, without that turn, and turns
// sent before the account came near its cap may still be out on it, other
// sessions' among them (yalifesign on X: capped at 90%, four or five
// sessions at once, used to 100%). So a turn near the cap also waits for
// every turn out on the account to come back, and reads its usage again
// when one came back since it was last read. The cap is then passed by
// the turns out as the account came near it, then by one turn at most,
// not by every turn at once.

import (
	"context"
	"sync"

	"github.com/lovephilo/mini-magpie/internal/hook"
)

var nearChecked hook.Slot[func(near bool)]

// SetNearChecked installs a test observer called right after each try's
// near-cap check, returning a restore function.
func SetNearChecked(fn func(near bool)) (restore func()) {
	return nearChecked.Set(fn)
}

// NotifyNearChecked invokes the registered near-cap observer, if any.
func NotifyNearChecked(near bool) {
	if fn, ok := nearChecked.Get(); ok && fn != nil {
		fn(near)
	}
}

// NearCapPoints is how many points under a cap an account takes one turn at a
// time: as careful caps read again (CarefulNear), a turn of a big model
// on a small plan spending a few points.
const NearCapPoints = CarefulNear

// PhaseQueue is the phase of a request that waits, before any try is begun,
// for the turn of an account near its usage cap: its route says it too
// (Route.Phase), so the Routing page says queued, not routing.
const PhaseQueue = "queue"

// NearCaps is each account's one turn near its cap, by candidate.who().
type NearCaps struct {
	// Check makes a turn's near-cap check and its count as out on the
	// account (lanes.plan) one step (#6958).
	Check sync.Mutex
	mu    sync.Mutex
	slots map[string]chan struct{}
	wait  int // turns waiting for a slot, for tests
}

func (n *NearCaps) slot(who string) chan struct{} {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.slots == nil {
		n.slots = map[string]chan struct{}{}
	}
	s, ok := n.slots[who]
	if !ok {
		s = make(chan struct{}, 1)
		n.slots[who] = s
	}
	return s
}

// Waiting is how many turns wait for an account's turn near its cap.
func (n *NearCaps) Waiting() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.wait
}

// TryTake takes who's turn when it is free, and gives back its release.
func (n *NearCaps) TryTake(who string) (func(), bool) {
	s := n.slot(who)
	select {
	case s <- struct{}{}:
		return releaseOnce(s), true
	default:
		return nil, false
	}
}

// Take waits for who's turn till ctx ends.
func (n *NearCaps) Take(ctx context.Context, who string) (func(), error) {
	s := n.slot(who)
	n.mu.Lock()
	n.wait++
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.wait--
		n.mu.Unlock()
	}()
	select {
	case s <- struct{}{}:
		return releaseOnce(s), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func releaseOnce(s chan struct{}) func() {
	var once sync.Once
	return func() { once.Do(func() { <-s }) }
}

// TurnSpends learns what a turn spends on each account, by candidate.who():
// as its usage moves up, by how much, over the turns that reading has
// that the one before it hadn't. A reply tells the usage as its turn
// begins, so turns out at the vendor, and those come back since the turn
// whose reply told it began, are in no reading yet: what they will spend
// is ahead of the reading.
type TurnSpends struct {
	mu sync.Mutex
	m  map[string]turnSpend
}

type turnSpend struct {
	used  float64 // the usage last known
	turns int     // turns come back that reading has
	per   float64 // what a turn spent then, at most MaxTurnSpend
}

// MaxTurnSpend bounds what one turn is taken to spend: a reading that
// moved by what the vendor's own app spent too is not one turn's.
const MaxTurnSpend = 2 * NearCapPoints

// Ahead notes who's usage, used, with turns come back and read of them
// in that reading at most (lanes.InReading), and answers what out turns
// at the vendor and those come back that no reading has yet will spend.
// Counting every turn come back as read, the turns of five sessions sent
// together, out as the reading was told, were never ahead of it, and the
// account went past its cap by a round of them (#6958).
func (t *TurnSpends) Ahead(who string, used float64, turns, read, out int) float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]turnSpend{}
	}
	read = min(read, turns)
	s, ok := t.m[who]
	switch {
	case !ok || used < s.used:
		// first known, or renewed: what a turn spent stands
		s.used, s.turns = used, read
	case used > s.used:
		if n := read - s.turns; n > 0 {
			s.per = min((used-s.used)/float64(n), MaxTurnSpend)
		}
		s.used, s.turns = used, read
	}
	t.m[who] = s
	return s.per * float64(out+max(turns-s.turns, 0))
}
