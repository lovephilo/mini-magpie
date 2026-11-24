package routing

// Sinking (01huadalang, a WorkBuddy user with several accounts): an
// account kept answering until it is rate limited, then given every
// request again as soon as its rest ends, is the one a vendor's risk
// control notices. With a provider's or group's Sink on, a key or account
// that answers 429 while it still has quota — a rate limit (failRate), not
// a plan used up — goes to the back of the order its routing gives,
// behind every one not rate limited since, the one that sank first ahead
// of those that sank after it. It comes back to the front only once those
// ahead of it have been rate limited in their turn: the load goes round
// the accounts, where without Sink it goes back to the first each time
// that one's rest ends.
//
// What sank is remembered in memory, until magpie restarts — or until it
// sinks again, which sends it to the back once more, or its rest is
// lifted by hand (Unrest), which puts it back in its place. Nothing else changes:
// a resting one still waits behind every one ready (restLast), an account
// out of quota or credit rests as before and doesn't sink, and with Sink
// off the order is the routing's alone.

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Sinking records when and in what order a key or model was rate-limited.
type Sinking struct {
	At time.Time // when it was rate limited
	N  uint64    // in what order it sank
}

var sunk = struct {
	sync.Mutex
	m map[string]Sinking // candidate restKey → when it sank
	n uint64
}{m: map[string]Sinking{}}

// Sink sends what rests by key to the back of the orders that sink.
func Sink(key string, now time.Time) {
	sunk.Lock()
	sunk.n++
	sunk.m[key] = Sinking{At: now, N: sunk.n}
	sunk.Unlock()
}

// Unsink takes what rests by key off the back of the orders that sink,
// its rest lifted by hand (Unrest): the next request asks it in its
// place, as the lift says.
func Unsink(key string) {
	sunk.Lock()
	delete(sunk.m, key)
	sunk.Unlock()
}

// UnsinkAll is Unsink for key and each of its models (restID, key/model):
// UnrestAll's lift of them all.
func UnsinkAll(key string) {
	sunk.Lock()
	for k := range sunk.m {
		if k == key || strings.HasPrefix(k, key+"/") {
			delete(sunk.m, k)
		}
	}
	sunk.Unlock()
}

// IsSunk reports whether key is currently sunk.
func IsSunk(key string) bool {
	sunk.Lock()
	defer sunk.Unlock()
	_, ok := sunk.m[key]
	return ok
}

// ResetSunk clears all recorded sink state (for tests).
func ResetSunk() {
	sunk.Lock()
	sunk.m = map[string]Sinking{}
	sunk.n = 0
	sunk.Unlock()
}

// SunkAt is when a candidate sank, if it did: its model alone (restID), as
// another magpie's model rate limited there sinks (remoteModelRest, #2167),
// or its whole key or account (restKey).
func SunkAt(restID, restKey string) (Sinking, bool) {
	sunk.Lock()
	defer sunk.Unlock()
	if s, ok := sunk.m[restID]; ok {
		return s, true
	}
	s, ok := sunk.m[restKey]
	return s, ok
}

// Sinks says whether an order routed so sends the rate limited back:
// in turn and by weight go round already, and a manual group has one
// member.
func Sinks(on bool, routing string) bool {
	return on && !GoesRound(routing) && routing != provider.Manual
}

// SinkOrder is the order of n candidates with those that sank moved
// behind the others, the one that sank first first; the others keep
// theirs. keys returns (restID, restKey) for index i.
func SinkOrder(n int, keys func(int) (restID, restKey string)) []int {
	idx := make([]int, n)
	seq := make([]uint64, n) // 0: never sank
	for i := range idx {
		idx[i] = i
		id, k := keys(i)
		if s, ok := SunkAt(id, k); ok {
			seq[i] = s.N
		}
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		switch sa, sb := seq[a], seq[b]; {
		case sa == sb:
			return 0
		case sa == 0:
			return -1
		case sb == 0:
			return 1
		case sa < sb:
			return -1
		}
		return 1
	})
	return idx
}
