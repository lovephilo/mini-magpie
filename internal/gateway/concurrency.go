package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// laneMate is where, after i, the first candidate is with a slot free now
// and room in its minute — another key or account of cands[i]'s provider,
// or in a routing group any member — when cands[i]'s key or account is
// full, or has sent its MaxRPM in the last minute; -1 when it isn't
// full, gave way once already, or none has room. A reserve is never one
// (keepAtOnce): it is held back for its provider not to be used from more
// accounts at once than it lets be, and a full lane is not a failure. Nor
// is one resting: its lane is free because it is resting, and a request
// handed to it for want of a slot would only ask it again before its rest
// is out.
func (s *Server) laneMate(cands []candidate, i int, group bool, gave map[string]bool) int {
	c := cands[i]
	who := c.who()
	if gave[who] || s.ready(c) {
		return -1
	}
	for j := i + 1; j < len(cands); j++ {
		m := cands[j]
		if m.who() == who || !group && m.p.ID != c.p.ID || m.reserve > 0 {
			continue
		}
		if _, resting := restedUntil(m); resting {
			continue
		}
		if s.ready(m) {
			return j
		}
	}
	return -1
}

// restedUntil is when c's rest ends, and whether it rests now: its key's
// or account's, else its model's (restingOf, without reading a key's
// allowance again).
func restedUntil(c candidate) (time.Time, bool) {
	r, ok := restOf(c.restKey())
	if !ok && c.restID() != c.restKey() {
		r, ok = restOf(c.restID())
	}
	return r.Until, ok
}

// waitMate is, for a request waiting in the full lane of cands[i], the
// first other candidate in routing's order that would take it now, with
// its slot taken for it (release): another key or account of cands[i]'s
// provider, or in a routing group any member, not tried yet by this
// request, not one that gave way (gave), not resting, with a slot free and
// room in its minute, and not held back as a reserve as its provider's
// accounts stand now (keepAtOnce over them as the rests are now, so a
// reserve that took a seat while the first rested gives it back once they
// are back). Those after i come first, then those of planned that probeOne
// left out for resting, back now. ok is false when none would; next is
// then when the soonest of those left out only for resting is back (zero
// for none), for the request to look again then. A fallback provider is
// never one, as with laneMate.
func (s *Server) waitMate(cands []candidate, i int, group bool, gave map[string]bool, planned []candidate) (mate candidate, release func(), next time.Time, ok bool) {
	c := cands[i]
	who := c.who()
	seat := func(m candidate) string { return m.who() + "|" + m.model }
	seen := map[string]bool{}
	for _, m := range cands[:i+1] {
		seen[seat(m)] = true
	}
	var pool []candidate
	for _, m := range append(slices.Clone(cands[i+1:]), planned...) {
		if !seen[seat(m)] {
			seen[seat(m)] = true
			pool = append(pool, m)
		}
	}
	// the reserves of each provider of the pool with accounts at once, as
	// its accounts' rests are now
	reserves := map[string]map[string]bool{}
	reserveNow := func(m candidate) bool {
		k := m.p.ID + "|" + m.model
		set, done := reserves[k]
		if !done {
			n := m.p.AtOnce()
			if n > 0 {
				var all []candidate
				for _, o := range append(slices.Clone(cands), planned...) {
					if o.p.ID == m.p.ID && o.model == m.model && !slices.ContainsFunc(all, func(a candidate) bool { return a.who() == o.who() }) {
						all = append(all, o)
					}
				}
				_, held := keepAtOnce(n, all, nil)
				set = map[string]bool{}
				for _, o := range held {
					set[o.who()] = true
				}
			}
			reserves[k] = set
		}
		return set[m.who()]
	}
	for _, m := range pool {
		if m.who() == who || gave[m.who()] || !group && m.p.ID != c.p.ID {
			continue
		}
		if until, resting := restedUntil(m); resting {
			if next.IsZero() || until.Before(next) {
				next = until
			}
			continue
		}
		if reserveNow(m) || !s.rpms.Free(m.who(), m.p.RPMLimit()) {
			continue
		}
		if rel, took := s.lanes.TryTake(m.who(), m.p.LaneLimit()); took {
			m.reserve = 0
			return m, rel, time.Time{}, true
		}
	}
	return candidate{}, nil, next, false
}

// movedAhead is cands with m at i, ahead of the one there, which keeps its
// place after it, and m left out where it stood after i.
func movedAhead(cands []candidate, i int, m candidate) []candidate {
	cs := slices.Clone(cands)
	for j := i + 1; j < len(cs); j++ {
		if cs[j].who() == m.who() && cs[j].model == m.model {
			cs = slices.Delete(cs, j, j+1)
			break
		}
	}
	return slices.Insert(cs, i, m)
}

// dropReserves leaves out, of the candidates after i, the reserves of
// provider id (keepAtOnce).
func dropReserves(cands []candidate, i int, id string) []candidate {
	tail := slices.DeleteFunc(slices.Clone(cands[i+1:]), func(m candidate) bool { return m.reserve > 0 && m.p.ID == id })
	return append(slices.Clone(cands[:i+1]), tail...)
}

// ready is whether c's request would go at once: a slot free in its lane,
// and room in its minute (rpm.go).
func (s *Server) ready(c candidate) bool {
	return s.lanes.Free(c.who(), c.p.LaneLimit()) && s.rpms.Free(c.who(), c.p.RPMLimit())
}

// laneMessage tells the agent why its request was turned away by c's
// queue: full, or waited out.
func laneMessage(c candidate, err error, queued int64) string {
	if e := (*errRPM)(nil); errors.As(err, &e) {
		return fmt.Sprintf("%s: %s; try again then", c.label(), e.Error())
	}
	lim := c.p.LaneLimit()
	if errors.Is(err, errQueueFull) {
		return fmt.Sprintf("%s: %d requests at once is its limit, and its queue is full (%d waiting); try again shortly", c.label(), lim, c.p.QueueLimit)
	}
	return fmt.Sprintf("%s: %d requests at once is its limit, and this one waited %.1fs for a free slot, as long as it may (%ds); try again shortly", c.label(), lim, float64(queued)/1000, c.p.QueueWait)
}

// concurrency tells each key's or account's Lane. It names the accounts,
// so it answers as quotas does: this machine, or one with the key of the
// gateway shared on the local network. Beside them it tells the whole
// gateway's count, limit or none (#2132, for a status bar): requests is
// every agent request in flight, the ones waiting for a slot among them
// (Busy.Requests, a GET like this one never counted), waiting is how many
// of those wait for a slot, and tools the Claude Code turns waiting on
// their caller's tool results, which are not requests. Each is 0 when
// idle, never left out.
// active lists those requests one by one (Active), [] when idle.
func (s *Server) concurrency(w http.ResponseWriter, r *http.Request) {
	if !local(r) && !sharedWith(r) {
		writeError(w, provider.Chat, http.StatusForbidden, "magpie's concurrency is told to another machine only when magpie is shared on the local network and the request carries its API key")
		return
	}
	if refuseHeld(w, r, heldRefused) {
		return
	}
	lanes := s.Lanes()
	waiting := 0
	for _, ln := range lanes {
		waiting += ln.Waiting
	}
	// and those waiting for a slot of their gateway key's (key_slots.go)
	keys := s.KeyLanes()
	for _, ln := range keys {
		waiting += ln.Waiting
	}
	b := s.Busy()
	writeJSON(w, 200, map[string]any{"object": "concurrency", "data": lanes, "requests": b.Requests, "keys": keys, "waiting": waiting, "tools": b.Tools, "active": s.Active()})
}

// Lanes is how each key or account with requests out or waiting stands,
// limit or none (Limit 0), by its who (provider, provider#key,
// provider@account).
func (s *Server) Lanes() map[string]Lane {
	return s.lanes.Snapshot("")
}
