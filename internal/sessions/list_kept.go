package sessions

import (
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// keptList is the listing listSessions last made, and what it was made
// from. The Sessions page lists every session every 15 s, and between two
// polls the files mostly haven't changed, while each listing grouped,
// sorted and assembled every one of them again: over ~17k real sessions
// ~25 ms and ~12 MB of a poll, before the page's own copies. Guarded by mu.
var keptList struct {
	files  []keptFile
	gen    uint64
	limit  int
	at     time.Time
	out    []Session
	prices map[string]*catalog.Price
	made   int // listings assembled: ListUnless's number for the one kept
}

// listKeptFor bounds how long a listing is reused.
var listKeptFor = time.Minute

// keptListing is the kept listing when it was made of files as they are
// now, at limit, with the prices and names it got still the same. It is
// the kept slice itself: a caller copies it before writing rows of it
// (List puts the aliases in).
func keptListing(files []file, limit int, price func(string) *catalog.Price) ([]Session, bool) {
	k := &keptList
	if k.out == nil || k.gen != cacheGeneration || k.limit != limit || time.Since(k.at) >= listKeptFor ||
		!keptStill(k.files, files, k.prices, price) {
		forgetKeptList()
		return nil, false
	}
	return k.out, true
}

// keepListing starts what keepList keeps: price and titles answer as they
// did, and note the answers.
func keepListing(files []file, limit int, price func(string) *catalog.Price) func(string) *catalog.Price {
	k := &keptList
	k.made++
	k.files, k.gen, k.limit, k.at = make([]keptFile, len(files)), cacheGeneration, limit, time.Now()
	for i, f := range files {
		k.files[i] = keptFileOf(f)
	}
	k.prices = map[string]*catalog.Price{}
	return func(model string) *catalog.Price {
		p := price(model)
		k.prices[model] = p
		return p
	}
}

// keepList keeps a copy of the completed session listing.
func keepList(out []Session) {
	keptList.out = slices.Clone(out)
}

func forgetKeptList() {
	keptList.files, keptList.out = nil, nil
	keptList.prices = nil
}
