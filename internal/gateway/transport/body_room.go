package transport

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/proc"
)

// BodyRoom bounds the decoded request bytes the gateway serves at once.
// One request's limit (defaultBodyLimit) bounds no sum: each body is held
// while its request is served, with what is made from it, the model
// rewritten, a translation to Chat, a plugin's base64 line, several times
// its size. On a 2 GiB server Codex turns of ~45 MiB, one after another
// and side by side, held the Go heap at ~500 MiB and the plugin host at
// ~500 MiB, into swap (jihuayu, #4004).
//
// A body of BodyRoomFree or more takes room for its size until its
// request ends. With too little left it waits its turn, first come first
// served, for requests to end, BodyRoomWait at most, and is answered 503
// with the provider not asked. A body bigger than the whole room runs
// alone. Small bodies, an agent's ordinary turns, pass without counting.
type BodyRoom struct {
	// OnWait, when non-nil, records the time a request spends waiting for
	// body room; it returns a stop function run when the wait ends.
	OnWait func(ctx context.Context, kind string) func()

	mu sync.Mutex
	// room is the most held at once; 0 no bound. sized says room was set.
	room  int64
	why   string
	sized bool
	held  int64
	// by is what each request being served holds, by its context, so a
	// body read twice in one request takes its room once
	by    map[context.Context]int64
	queue []*bodyWaiter
}

// NewBodyRoom constructs a BodyRoom with a fixed capacity (room == 0 means
// unbounded) and an optional wait observer.
func NewBodyRoom(room int64, why string, onWait func(context.Context, string) func()) *BodyRoom {
	return &BodyRoom{OnWait: onWait, room: room, why: why, sized: true}
}

type bodyWaiter struct {
	ctx context.Context
	n   int64
	in  chan struct{} // closed when let in
}

// BodyRoomFree is the size a body takes room from; smaller ones pass.
const BodyRoomFree = 1 << 20

// bodyRoomWaitNanos is how long a body waits for room before its request is
// answered 503: within unroutedMost, which the wait counts toward
// (OnWait), so the answer says why.
var bodyRoomWaitNanos atomic.Int64

func init() {
	bodyRoomWaitNanos.Store(int64(100 * time.Second))
}

// BodyRoomWait returns the maximum duration a request waits for body room.
func BodyRoomWait() time.Duration { return time.Duration(bodyRoomWaitNanos.Load()) }

// SetBodyRoomWait overrides the body-room wait timeout and returns a restore
// function.
func SetBodyRoomWait(d time.Duration) func() {
	prev := bodyRoomWaitNanos.Swap(int64(d))
	return func() { bodyRoomWaitNanos.Store(prev) }
}

// BodyRoomFloor is the least room, however small the machine.
const BodyRoomFloor = 64 << 20

// BodyRoomSize is a thirty-second of what magpie's processes may use
// (MemLimit on Linux, the computer's memory elsewhere), BodyRoomFloor at
// least: a 44 MiB Responses turn sent on as Chat peaked at ~700 MiB of Go
// heap on its way, garbage not yet collected included, and a plugin's host
// holds more. Where neither is known there is no bound: a limit not known
// is not a small one.
func BodyRoomSize() (int64, string) {
	goos, root := MemEnv()
	limit, why := MemLimit(goos, root)
	if limit <= 0 && MemOwn() {
		limit, why = proc.MemTotal(), "the computer's memory"
	}
	if limit <= 0 {
		return 0, ""
	}
	return max(limit/32, BodyRoomFloor), fmt.Sprintf("a thirty-second of %d MiB (%s)", limit>>20, why)
}

// BodyFull is the error of a body that found no room in BodyRoomWait.
type BodyFull struct {
	n, held, room int64
	why           string
	waited        time.Duration
}

func (e *BodyFull) Error() string {
	return fmt.Sprintf("magpie is serving %d MiB of request bodies at once, as much as it holds (%d MiB, %s), "+
		"and none of them ended within %s to make room for this %d MiB one; the provider was not asked",
		e.held>>20, e.room>>20, e.why, e.waited, e.n>>20)
}

// Snapshot returns the current held bytes, total room capacity, sizing reason,
// and waiting request count.
func (b *BodyRoom) Snapshot() (held, room int64, why string, waiting int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held, b.room, b.why, len(b.queue)
}

// Held returns the bytes currently held across active requests.
func (b *BodyRoom) Held() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held
}

// QueueLen returns the number of requests currently waiting for room.
func (b *BodyRoom) QueueLen() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.queue)
}

// Take holds n bytes of room for the request ctx belongs to until ctx is
// done, waiting its turn for it. A request takes it on its Content-Length
// before its body is read, so the ones waiting don't hold theirs, and
// again on the body read, which only adds what that is over the first. A
// ctx that is never done (a caller's own) takes nothing, since nothing
// would give it back.
func (b *BodyRoom) Take(ctx context.Context, n int64) error {
	if n < BodyRoomFree || ctx.Done() == nil {
		return nil
	}
	b.mu.Lock()
	if !b.sized {
		b.sized = true
		b.room, b.why = BodyRoomSize()
	}
	if h, ok := b.by[ctx]; ok || b.room <= 0 {
		if ok && n > h {
			// the body read is bigger than its request said, a compressed
			// one: it holds what it is, let in already
			b.held += n - h
			b.by[ctx] = n
		}
		b.mu.Unlock()
		return nil
	}
	w := &bodyWaiter{ctx: ctx, n: n, in: make(chan struct{})}
	b.queue = append(b.queue, w)
	b.letIn()
	held, room, why := b.held, b.room, b.why
	b.mu.Unlock()
	select {
	case <-w.in:
		return nil
	default:
	}
	start := time.Now()
	log.Printf("gateway: a %d MiB request body waits for room: %d MiB of %d MiB held (%s)", n>>20, held>>20, room>>20, why)
	if b.OnWait != nil {
		defer b.OnWait(ctx, "body room")()
	}
	timer := time.NewTimer(BodyRoomWait())
	defer timer.Stop()
	var err error
	select {
	case <-w.in:
		return nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-timer.C:
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-w.in:
		return nil // let in as it gave up: it holds the room, and ctx gives it back
	default:
	}
	b.queue = slices.DeleteFunc(b.queue, func(q *bodyWaiter) bool { return q == w })
	b.letIn() // one ahead gone may let the next in
	if err != nil {
		return err
	}
	return &BodyFull{n: n, held: b.held, room: b.room, why: b.why, waited: time.Since(start).Round(time.Second)}
}

// letIn lets in, in order, each waiter there is room for: one bigger than
// the room when nothing is held. b.mu is held.
func (b *BodyRoom) letIn() {
	for len(b.queue) > 0 {
		w := b.queue[0]
		if b.held > 0 && b.held+w.n > b.room {
			return
		}
		b.queue = b.queue[1:]
		if b.by == nil {
			b.by = map[context.Context]int64{}
		}
		b.held += w.n
		b.by[w.ctx] = w.n
		close(w.in)
		ctx := w.ctx
		context.AfterFunc(ctx, func() { b.give(ctx) })
	}
}

// give returns what ctx's request held.
func (b *BodyRoom) give(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held -= b.by[ctx]
	delete(b.by, ctx)
	b.letIn()
}
