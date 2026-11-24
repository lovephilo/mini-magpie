package routing

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// ErrQueueFull and ErrQueueWait turn a request away from a lane: its queue
// at its bound, or the request waited as long as it may.
var (
	ErrQueueFull = errors.New("queue full")
	ErrQueueWait = errors.New("waited too long")
)

// ErrMoved is a request that left its lane's queue for another key or
// account with room (waitMate): nobody failed, and it is asked there.
var ErrMoved = errors.New("gave way to one with room")

// LaneRecheck is how often a request waiting in a lane looks again for
// another with room with nothing given back meanwhile: a minute's room
// (MaxRPM) comes back with nothing said.
const LaneRecheck = 5 * time.Second

// Lane is how a key's or account's requests stand: out at the vendor, and
// waiting their turn.
type Lane struct {
	Busy    int `json:"busy"`
	Waiting int `json:"waiting"`
	Limit   int `json:"limit"`
}

// Lanes are the slots of each key or account with a limit, and the count
// of those out on one without (limit 0), which take no slot and never wait.
type Lanes struct {
	mu sync.Mutex
	m  map[string]*lane
	// freed is closed, and made afresh, each time a slot of any lane is
	// given back or a rest is lifted (Signal): a request waiting in one
	// lane looks then for another with room (waitMate)
	freed chan struct{}
	// ended is when a turn on each key or account last gave its slot
	// back, its reply read to the end: what it spent is counted by then
	// (cap_near.go reads usage again after it)
	ended map[string]time.Time
	turns map[string]int // how many turns each has had come back
	idles int            // turns waiting in Idle, for tests
	// planned is each's turns found not near a usage cap that haven't
	// taken their lane yet: out on it already, for Out and Idle (#6958)
	planned map[string]int
	// read is how many turns had come back on each when one of its turns
	// last took its lane: a reply tells the usage as its turn begins, so
	// the reading it brings has those turns and none come back since
	// (cap_near.go, #6958)
	read map[string]int
}

// lane is one key's or account's: how many are out, and who waits, first
// first.
type lane struct {
	limit int
	busy  int
	queue []chan struct{}
}

// Began notes that one of who's turns took its lane now.
func (l *Lanes) Began(who string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.read == nil {
		l.read = map[string]int{}
	}
	l.read[who] = l.turns[who]
}

// InReading is how many of who's turns come back the reading last told
// has at most: those come back as one of its turns last took its lane.
func (l *Lanes) InReading(who string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.read[who]
}

// Plan counts a turn out on who before it takes its lane, and gives back
// the func that stops counting it: called once its lane counts it, or as
// it leaves.
func (l *Lanes) Plan(who string) func() {
	l.mu.Lock()
	if l.planned == nil {
		l.planned = map[string]int{}
	}
	l.planned[who]++
	l.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			if l.planned[who]--; l.planned[who] <= 0 {
				delete(l.planned, who)
			}
			l.signalLocked()
			l.mu.Unlock()
		})
	}
}

// signalLocked wakes every request waiting in a lane to look for another
// with room. l.mu is held.
func (l *Lanes) signalLocked() {
	if l.freed != nil {
		close(l.freed)
		l.freed = nil
	}
}

// Signal wakes every request waiting in a lane to look for another with room.
func (l *Lanes) Signal() {
	l.mu.Lock()
	l.signalLocked()
	l.mu.Unlock()
}

// TryTake takes one of who's slots if one is free now and nobody waits
// for it: no limit, or room. false takes none.
func (l *Lanes) TryTake(who string, limit int) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]*lane{}
	}
	ln := l.m[who]
	if ln == nil {
		ln = &lane{}
		l.m[who] = ln
	}
	if limit > 0 && (ln.busy >= limit || len(ln.queue) > 0) {
		l.drop(who, ln)
		return nil, false
	}
	ln.limit = max(limit, 0)
	ln.busy++
	return l.releaser(who, ln), true
}

// Acquire waits for one of who's limit slots, in turn, with no bound on
// the queue or the wait. It answers the release, to call once the request
// is done with the vendor, and false with no slot taken when ctx ended
// first. A limit of 0 never waits; the request is only counted.
func (l *Lanes) Acquire(ctx context.Context, who string, limit int, onPhase func(context.Context, string) func()) (release func(), ok bool) {
	release, _, err := l.Take(ctx, who, limit, 0, 0, nil, onPhase)
	return release, err == nil
}

// Take is Acquire with at most queue waiting (0: no bound) for at most
// wait (0: as long as it takes): ErrQueueFull, ErrQueueWait, or ctx's
// error when it ended first, with no slot taken. waited is how long it
// stood in the queue: 0 when a slot was free at once or there is no
// limit, so a request that never queued never reads as queued (#2153).
// move, when not nil, is asked while it waits — at once, each time a slot
// of any lane is given back, at the time it names and every LaneRecheck —
// whether the request goes to another key or account instead (waitMate,
// which takes that one's slot): true leaves the queue with ErrMoved.
func (l *Lanes) Take(ctx context.Context, who string, limit, queue int, wait time.Duration, move func() (bool, time.Time), onPhase func(context.Context, string) func()) (release func(), waited time.Duration, err error) {
	l.mu.Lock()
	if l.m == nil {
		l.m = map[string]*lane{}
	}
	ln := l.m[who]
	if ln == nil {
		ln = &lane{}
		l.m[who] = ln
	}
	if limit <= 0 {
		// the limit was lifted: whoever waits goes now. With none, the
		// request is still counted while it is out, for the pill that
		// says how many run (chentuoyan on Discord)
		ln.limit = 0
		ln.grant()
		ln.busy++
		l.mu.Unlock()
		return l.releaser(who, ln), 0, nil
	}
	ln.limit = limit
	ln.grant() // a limit raised lets more of those waiting go
	if ln.busy < limit && len(ln.queue) == 0 {
		ln.busy++
		l.mu.Unlock()
		return l.releaser(who, ln), 0, nil
	}
	if queue > 0 && len(ln.queue) >= queue {
		l.mu.Unlock()
		return nil, 0, ErrQueueFull
	}
	ch := make(chan struct{})
	ln.queue = append(ln.queue, ch)
	l.mu.Unlock()
	if onPhase != nil {
		defer onPhase(ctx, "slot")()
	}
	queued := time.Now()
	var timeout <-chan time.Time
	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		timeout = t.C
	}
	err = l.await(ctx, ch, timeout, move)
	if err == nil {
		return l.releaser(who, ln), time.Since(queued), nil
	}
	waited = time.Since(queued)
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, c := range ln.queue {
		if c == ch {
			ln.queue = append(ln.queue[:i], ln.queue[i+1:]...)
			l.drop(who, ln)
			return nil, waited, err
		}
	}
	// granted as it gave up: the slot is given on to the next
	ln.busy--
	ln.grant()
	l.drop(who, ln)
	l.signalLocked()
	return nil, waited, err
}

// await waits for ch, the request's turn in its lane: nil then, else
// ctx's error, ErrQueueWait at timeout, or ErrMoved once move says it goes
// elsewhere.
func (l *Lanes) await(ctx context.Context, ch chan struct{}, timeout <-chan time.Time, move func() (bool, time.Time)) error {
	for {
		var freed chan struct{}
		var again <-chan time.Time
		var t *time.Timer
		if move != nil {
			l.mu.Lock()
			if l.freed == nil {
				l.freed = make(chan struct{})
			}
			freed = l.freed
			l.mu.Unlock()
			select {
			case <-ch:
				return nil // its turn came first: it goes where it waited
			default:
			}
			ok, next := move()
			if ok {
				return ErrMoved
			}
			d := LaneRecheck
			if !next.IsZero() {
				d = min(d, max(time.Until(next), time.Millisecond))
			}
			t = time.NewTimer(d)
			again = t.C
		}
		select {
		case <-ch:
			if t != nil {
				t.Stop()
			}
			return nil
		case <-ctx.Done():
			if t != nil {
				t.Stop()
			}
			return ctx.Err()
		case <-timeout:
			if t != nil {
				t.Stop()
			}
			return ErrQueueWait
		case <-freed:
		case <-again:
		}
		if t != nil {
			t.Stop()
		}
	}
}

// Free says whether a request for who would be sent at once: no limit, or
// a slot free and nobody waiting for it.
func (l *Lanes) Free(who string, limit int) bool {
	if limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ln := l.m[who]
	return ln == nil || ln.busy < limit && len(ln.queue) == 0
}

// releaser gives the slot back, once however often it is called.
func (l *Lanes) releaser(who string, ln *lane) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			if l.ended == nil {
				l.ended = map[string]time.Time{}
			}
			l.ended[who] = time.Now()
			if l.turns == nil {
				l.turns = map[string]int{}
			}
			l.turns[who]++
			ln.busy--
			ln.grant()
			l.drop(who, ln)
			l.signalLocked()
			l.mu.Unlock()
		})
	}
}

// Out is how many of who's turns are out at the vendor now, those found
// not near its cap on their way to their lane among them (Plan), when one
// last came back, and how many have come back.
func (l *Lanes) Out(who string) (busy int, ended time.Time, turns int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	busy = l.planned[who]
	if ln := l.m[who]; ln != nil {
		busy += ln.busy
	}
	return busy, l.ended[who], l.turns[who]
}

// Idle waits till no more than own of who's slots are taken (the
// caller's own), or ctx ends.
func (l *Lanes) Idle(ctx context.Context, who string, own int) error {
	for {
		l.mu.Lock()
		busy := l.planned[who]
		if ln := l.m[who]; ln != nil {
			busy += ln.busy
		}
		if busy <= own {
			l.mu.Unlock()
			return nil
		}
		if l.freed == nil {
			l.freed = make(chan struct{})
		}
		freed := l.freed
		l.idles++
		l.mu.Unlock()
		var err error
		select {
		case <-freed:
		case <-ctx.Done():
			err = ctx.Err()
		}
		l.mu.Lock()
		l.idles--
		l.mu.Unlock()
		if err != nil {
			return err
		}
	}
}

// Idling is how many turns wait in Idle.
func (l *Lanes) Idling() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.idles
}

// Snapshot returns a copy of each active lane's counts. If stripPrefix is
// non-empty, it is trimmed from each map key.
func (l *Lanes) Snapshot(stripPrefix string) map[string]Lane {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]Lane{}
	for who, ln := range l.m {
		k := who
		if stripPrefix != "" {
			k = strings.TrimPrefix(k, stripPrefix)
		}
		out[k] = Lane{Busy: ln.busy, Waiting: len(ln.queue), Limit: ln.limit}
	}
	return out
}

// grant lets those first in the queue go while there is room.
func (ln *lane) grant() {
	for len(ln.queue) > 0 && (ln.limit <= 0 || ln.busy < ln.limit) {
		ln.busy++
		close(ln.queue[0])
		ln.queue = ln.queue[1:]
	}
}

// drop forgets a lane nobody holds or waits on.
func (l *Lanes) drop(who string, ln *lane) {
	if ln.busy <= 0 && len(ln.queue) == 0 && l.m[who] == ln {
		delete(l.m, who)
	}
}
