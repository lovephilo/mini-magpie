package tools

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A search API given several keys (#1477) spreads its searches over them
// (SlouchyQuill on Discord, after dsh-tavily-pool): each search starts
// from the next key, or from the first when the API is set to use them in
// order (provider.SearchPickOrder). A key the API refused lately, or one a
// quota read found used up, rests: it is asked only after every key that
// isn't resting, the one whose rest ends first before the others, so a
// search still has every key to fall back on.

// KeyRest is why a key rests, and until when.
type KeyRest struct {
	Until time.Time
	Why   string // "turned away", "out of credit", "rate limited", "used up"
}

var (
	// searchRests is, by SearchKeyID, the KeyRest of each key resting
	searchRests sync.Map
	// searchTurns is, by vendor, how many searches have taken a turn: the
	// key the next one starts from
	searchTurns sync.Map
)

// SearchKeyID is how a key is known here: its vendor and a hash, so no
// map, log or dump holds the key itself.
func SearchKeyID(vendor, key string) string {
	sum := sha256.Sum256([]byte(key))
	return vendor + " " + hex.EncodeToString(sum[:8])
}

// The rests a refusal earns. A rate limit says when to come back
// (Retry-After), held between its bounds; a key turned away (401/403) may
// be fixed by the user, so it is tried again in a few minutes; one out of
// credit gets its credit back no sooner than a top-up, so it rests longer.
const (
	RateLimitRest    = time.Minute
	RateLimitRestMin = 30 * time.Second
	RateLimitRestMax = 10 * time.Minute
	TurnedAwayRest   = 10 * time.Minute
	OutOfCreditRest  = time.Hour
)

// SearchRestFor is how long a key a search API refused with this status rests,
// and why. 432 and 433 are Tavily's own (its plan's and its pay-as-you-go
// limit), out of credit there; from any other API they are only a refusal,
// and rest as a rate limit does.
func SearchRestFor(vendor string, status int, retryAfter string, now time.Time) (time.Duration, string) {
	switch {
	case status == 401 || status == 403:
		return TurnedAwayRest, "turned away"
	case status == 402, vendor == "tavily" && (status == 432 || status == 433):
		return OutOfCreditRest, "out of credit"
	}
	d := RateLimitRest
	if s, err := strconv.Atoi(retryAfter); err == nil && s >= 0 {
		d = time.Duration(s) * time.Second
	} else if at, err := http.ParseTime(retryAfter); err == nil {
		d = at.Sub(now)
	}
	return min(max(d, RateLimitRestMin), RateLimitRestMax), "rate limited"
}

// RestSearchKey sets a key resting for d; a rest it has that ends later
// is kept.
func RestSearchKey(vendor, key string, d time.Duration, why string, now time.Time) {
	r := KeyRest{Until: now.Add(d).Round(0), Why: why}
	if was, ok := SearchKeyRestAt(vendor, key, now); ok && was.Until.After(r.Until) {
		return
	}
	searchRests.Store(SearchKeyID(vendor, key), r)
}

// SetSearchKeyRest directly stores a rest record for tests (e.g. expired entries).
func SetSearchKeyRest(vendor, key string, r KeyRest) {
	searchRests.Store(SearchKeyID(vendor, key), r)
}

// WakeSearchKey ends a key's rest: it answered, or a quota read found it
// has credit.
func WakeSearchKey(vendor, key string) { searchRests.Delete(SearchKeyID(vendor, key)) }

// SearchKeyRestAt is the rest a key is in at now, if it is.
func SearchKeyRestAt(vendor, key string, now time.Time) (KeyRest, bool) {
	v, ok := searchRests.Load(SearchKeyID(vendor, key))
	if !ok {
		return KeyRest{}, false
	}
	r := v.(KeyRest)
	if !now.Before(r.Until) {
		return KeyRest{}, false
	}
	return r, true
}

// SearchKeyRest is why a search API's key rests now (SearchKeyOrder asks
// it last), and until when; "" when it doesn't.
func SearchKeyRest(vendor, key string) (string, time.Time) {
	if r, ok := SearchKeyRestAt(vendor, key, time.Now()); ok {
		return r.Why, r.Until
	}
	return "", time.Time{}
}

// SearchKeyOrder is the order a search asks a's keys in, by their index:
// from the key whose turn it is (the first, for SearchPickOrder), each
// key resting put after those that aren't, the soonest awake first.
// Taking turns, each call moves the next search on by one.
func SearchKeyOrder(a provider.SearchAPI, keys []string, now time.Time) []int {
	n := len(keys)
	start := 0
	if a.Pick != provider.SearchPickOrder && n > 1 {
		v, _ := searchTurns.LoadOrStore(a.Vendor, new(atomic.Uint64))
		start = int((v.(*atomic.Uint64).Add(1) - 1) % uint64(n))
	}
	order := make([]int, 0, n)
	var resting []int
	until := map[int]time.Time{}
	for k := range n {
		i := (start + k) % n
		if r, ok := SearchKeyRestAt(a.Vendor, keys[i], now); ok {
			resting, until[i] = append(resting, i), r.Until
			continue
		}
		order = append(order, i)
	}
	slices.SortStableFunc(resting, func(x, y int) int { return until[x].Compare(until[y]) })
	return append(order, resting...)
}

// ForgetSearchKeys forgets every rest and turn: a test's fresh start.
func ForgetSearchKeys() {
	searchRests.Clear()
	searchTurns.Clear()
}

// VisitSearchKeyState visits every entry stored in the search key rest and
// rotation tables (used by tests verifying raw keys are never stored).
func VisitSearchKeyState(fn func(k, v any)) {
	for _, m := range []*sync.Map{&searchRests, &searchTurns} {
		m.Range(func(k, v any) bool {
			fn(k, v)
			return true
		})
	}
}

// KeyLabel is how an error names one of several keys: its place in the
// list and the key masked.
func KeyLabel(i int, key string) string {
	return "key " + strconv.Itoa(i+1) + " (" + cmp.Or(provider.MaskSearchKey(key), "none") + ")"
}
