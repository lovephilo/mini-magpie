package sessions

import (
	"reflect"
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// keptStats are the ranges statsReadAll last read, and what they were read
// from. The Usage page asks for its range every 10 s and the Sessions page
// for 7, 30 and every day every 15 s; between two polls the files mostly
// haven't changed, and each read put every session of every range together
// again: ~1.1 GB a minute and a third, a fifth of all magpie allocated
// (#2278). Guarded by mu.
var keptStats struct {
	files []keptFile
	today time.Time
	gen   uint64
	// names are the aliases the ranges' models are counted under
	// (provider.UsageNamesKey)
	names  string
	ranges map[int]Stats
	// native is every listed session's agent|id, nil when no read asked
	// for it; shared, so read only
	native map[string]bool
	prices map[string]*catalog.Price
}

// keptFile is what of a listed file a range's stats are made from: its
// parse (a published parse is never written, a changed file gets a new
// one), and what the listing says of it.
type keptFile struct {
	path, key, agent string
	size             int64
	mod              int64
	main, readOnly   bool
	st               *state
}

func keptFileOf(f file) keptFile {
	return keptFile{path: f.path, key: f.key, agent: f.agent, size: f.size, mod: f.mod.UnixNano(),
		main: f.main, readOnly: f.readOnly, st: cache[f.path]}
}

// keptFor reports whether the kept ranges were read from files as they
// are now, today, with the prices and names they got still the same. When
// they weren't, what was kept is let go.
func keptFor(files []file, today time.Time, names string, price func(string) *catalog.Price) bool {
	k := &keptStats
	same := k.ranges != nil && k.gen == cacheGeneration && k.today.Equal(today) && k.names == names &&
		keptStill(k.files, files, k.prices, price)
	if !same {
		forgetKeptStats()
		k.files, k.today, k.gen, k.names = make([]keptFile, len(files)), today, cacheGeneration, names
		for i, f := range files {
			k.files[i] = keptFileOf(f)
		}
		k.ranges, k.prices = map[int]Stats{}, map[string]*catalog.Price{}
	}
	return same
}

// keptStill checks the files, their parses and the prices used to build stats.
func keptStill(kept []keptFile, files []file, prices map[string]*catalog.Price, price func(string) *catalog.Price) bool {
	if len(kept) != len(files) {
		return false
	}
	for i := range files {
		if kept[i] != keptFileOf(files[i]) {
			return false
		}
	}
	for model, p := range prices {
		if !reflect.DeepEqual(price(model), p) {
			return false
		}
	}
	return true
}

// keptRanges is how many ranges are kept: the page asks for three, and a
// days= of any other number is not kept beside them for ever.
const keptRanges = 8

// keepRange keeps st as days' Stats, letting go of a range asked is not
// among when there are keptRanges already.
func keepRange(days int, st Stats, asked []int) {
	if len(keptStats.ranges) >= keptRanges {
		for d := range keptStats.ranges {
			if !slices.Contains(asked, d) {
				delete(keptStats.ranges, d)
				break
			}
		}
	}
	keptStats.ranges[days] = st
}

func keptPrice(price func(string) *catalog.Price) func(string) *catalog.Price {
	return func(model string) *catalog.Price {
		p := price(model)
		keptStats.prices[model] = p
		return p
	}
}

func forgetKeptStats() {
	keptStats.files, keptStats.ranges, keptStats.native = nil, nil, nil
	keptStats.prices = nil
}

// ForgetKeptRanges lets go of the ranges' Stats kept for the next read,
// and what they were checked against, once no page has asked for a while.
// The parsed files stay: a page that asks again sums them up again
// (~0.1 s for a long history) and reads no file.
func ForgetKeptRanges() {
	mu.Lock()
	defer mu.Unlock()
	forgetKeptStats()
}
