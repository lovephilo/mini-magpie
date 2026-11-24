package observability

import (
	"runtime/debug"
	"sync"
	"time"
)

// A request's body is held several times over while it is served (as
// read, masked, captured for the log), and Go keeps the pages it freed
// after: a tray magpie with ~60 requests an hour sat at 725 MB of private
// working set after a collection, its heap holding 1088 MB of which 315 MB
// was live (#3472). Go's scavenger hands such pages back only slowly, and
// not while the next collection's goal covers them. So once the gateway
// has had nothing in flight for IdleRelease, what its requests left is
// handed back at once, as the warm-up does with what its reads left.

// IdleRelease is how long the gateway rests before releasing idle heap pages.
const IdleRelease = 30 * time.Second

// IdleMemory manages a Server's release of idle memory: tests may configure
// Rest and Release directly.
type IdleMemory struct {
	mu      sync.Mutex
	due     *time.Timer   // the release to come, or nil
	Rest    time.Duration // IdleRelease when zero
	Release func()        // debug.FreeOSMemory when nil
}

// Stop calls off the release to come.
func (m *IdleMemory) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.due != nil {
		m.due.Stop()
		m.due = nil
	}
}

// Armed reports whether an idle release timer is currently pending.
func (m *IdleMemory) Armed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.due != nil
}

// RestFor returns the configured idle duration before releasing memory.
func (m *IdleMemory) RestFor() time.Duration {
	if m.Rest > 0 {
		return m.Rest
	}
	return IdleRelease
}

// Arm schedules ReleaseIfResting after d, unless a timer is already pending.
func (m *IdleMemory) Arm(d time.Duration, inFlight, lastDone func() int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.due == nil {
		m.due = time.AfterFunc(d, func() {
			m.ReleaseIfResting(inFlight, lastDone)
		})
	}
}

// ReleaseIfResting hands memory back when nothing has been in flight for
// RestFor. A request in flight now arms it again when it ends, and a
// rest not long enough yet waits out the rest of it.
func (m *IdleMemory) ReleaseIfResting(inFlight, lastDone func() int64) {
	m.mu.Lock()
	m.due = nil
	m.mu.Unlock()
	if inFlight() != 0 {
		return
	}
	if wait := m.RestFor() - time.Since(time.Unix(0, lastDone())); wait > 0 {
		m.Arm(wait, inFlight, lastDone)
		return
	}
	if m.Release != nil {
		m.Release()
		return
	}
	debug.FreeOSMemory()
}
