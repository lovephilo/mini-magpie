package gateway

import (
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Busy reports in-flight requests and when the last request ended.
type Busy struct {
	Requests int       `json:"requests"`
	Tools    int       `json:"tools"` // read from older gateways
	Last     time.Time `json:"-"`
}

// Any is whether there is anything in flight.
func (b Busy) Any() bool { return b.Requests > 0 || b.Tools > 0 }

// Busy says what is in flight at the gateway now.
func (s *Server) Busy() Busy {
	b := Busy{Requests: int(s.inFlight.Load())}
	if n := s.lastDone.Load(); n != 0 {
		b.Last = time.Unix(0, n)
	}
	return b
}

// counted is h with its requests counted for Busy.
func (s *Server) counted(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || strings.HasPrefix(r.URL.Path, "/_magpie/") || strings.HasPrefix(r.URL.Path, "/mcp/") {
			h.ServeHTTP(w, r)
			return
		}
		s.inFlight.Add(1)
		r, done := s.active.add(r)
		shut := func() {}
		if f := inflightOf(r.Context()); f != nil {
			f.mu.Lock()
			f.tr = &s.trace
			f.curves = &s.curves
			f.mu.Unlock()
			// the session's curve counts it in flight, its tool gaps
			// being the time between
			shut = s.curves.Open(f.agent, f.session)
		}
		w, r, unwatch := s.watchUnrouted(w, r, inflightOf(r.Context()))
		defer func() {
			// a panic is net/http's to recover, as before; the routes it
			// left in flight end first (#2386)
			if p := recover(); p != nil {
				s.endBroken(inflightOf(r.Context()))
				defer panic(p)
			}
			unwatch()
			shut()
			done()
			s.lastDone.Store(time.Now().UnixNano())
			if s.inFlight.Add(-1) == 0 {
				s.armRelease(s.idle.RestFor())
			}
		}()
		h.ServeHTTP(w, r)
	})
}

// busyCounters are the Server's counts for Busy.
type busyCounters struct {
	inFlight atomic.Int64
	lastDone atomic.Int64 // unix ns
	active   inflights    // what each is, for /v1/magpie/concurrency
	// handing back what requests left once it rests (idle_memory.go)
	idle idleMemory
	// each session's output speed, for the Sessions page (session_speed.go)
	curves curveMeter
}
