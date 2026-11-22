package usage

import (
	"slices"
	"time"
)

// pairMemo reuses the duplicate and matched row sets by chunk serial.
type pairMemo struct {
	since, until time.Time
	// serials are the chunks' in pairRows' order, each set ended by a 0;
	// a chunk without a serial (the probes') is named by its rows instead
	serials       []uint64
	skip, matched map[uint64][]uint64 // refSets, by serial
}

// pairSerials names the chunks of a pairing, or is false when two have
// no serial and so can't be told apart.
func pairSerials(sets ...[]*rowChunk) ([]uint64, bool) {
	var out []uint64
	unnamed := false
	for _, set := range sets {
		for _, c := range set {
			s := c.serial
			if s == 0 {
				if unnamed || len(c.Archive) != 0 {
					return nil, false
				}
				unnamed = true
				s = unnamedSerial(c)
			}
			out = append(out, s)
		}
		out = append(out, 0)
	}
	return out, true
}

// unnamedSerial stands for a chunk made again for each query, the probes':
// its rows are named by their place in the log and their time.
func unnamedSerial(c *rowChunk) uint64 {
	h := mix(6, uint64(len(c.Rows)))
	for i := range c.Rows {
		h = mix(h, uint64(c.Rows[i].Order), uint64(c.Rows[i].Time().UnixNano()))
	}
	return h | 1
}

// pairRowsMemo is pairRows, through old when it paired these chunks over
// the same window. The memo it returns is for the next call (nil: none).
func pairRowsMemo(p Period, now time.Time, gateways, chunks, others []*rowChunk, old *pairMemo) (*pairedRows, *pairMemo) {
	priceStubs(gateways)
	since, until := p.Since(now), p.Until(now)
	serials, ok := pairSerials(gateways, chunks, others)
	if !ok {
		return pairRows(p, now, gateways, chunks, others), nil
	}
	if old != nil && old.since.Equal(since) && old.until.Equal(until) && slices.Equal(old.serials, serials) {
		return old.apply(serials, gateways, chunks, others), old
	}
	ps := pairRows(p, now, gateways, chunks, others)
	return ps, memoOf(ps, serials)
}

// pairEvery shares the full-history matching with narrower reporting windows.
func pairEvery(since, now time.Time, gateways, chunks, others []*rowChunk, cache *partCache) *pairedRows {
	ps, next := pairRowsMemo(All, now, gateways, chunks, others, cache.pairs)
	if next != cache.pairs {
		cache.pairsNext = next
	}
	ps.since = since
	return ps
}

// memoOf saves the result of pairing the chunks.
func memoOf(ps *pairedRows, serials []uint64) *pairMemo {
	m := &pairMemo{since: ps.since, until: ps.until, serials: serials}
	named := make(map[*rowChunk]uint64, len(ps.all))
	k := 0
	for _, c := range ps.all {
		for serials[k] == 0 {
			k++
		}
		named[c] = serials[k]
		k++
	}
	refs := func(set refSet) map[uint64][]uint64 {
		out := make(map[uint64][]uint64, len(set))
		for c, b := range set {
			out[named[c]] = slices.Clone(b)
		}
		return out
	}
	m.skip, m.matched = refs(ps.skip), refs(ps.matched)
	return m
}

// apply is the pairing m remembers, on these chunks.
func (m *pairMemo) apply(serials []uint64, sets ...[]*rowChunk) *pairedRows {
	var all []*rowChunk
	by := make(map[uint64]*rowChunk, len(serials))
	k := 0
	for _, set := range sets {
		for _, c := range set {
			s := serials[k]
			k++
			by[s] = c
			all = append(all, c)
		}
		k++
	}
	refs := func(set map[uint64][]uint64) refSet {
		out := make(refSet, len(set))
		for s, b := range set {
			out[by[s]] = slices.Clone(b)
		}
		return out
	}
	return &pairedRows{all: all, skip: refs(m.skip), matched: refs(m.matched), since: m.since, until: m.until}
}
