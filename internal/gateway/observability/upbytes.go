package observability

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"

	"github.com/lovephilo/mini-magpie/internal/usage"
)

// UpBytes is what a request's tries sent up to the vendor, kept in the
// request's context as a tool call's mcpUse is: forwardOnce adds a try's
// bytes where it already has them (sent), and the request's ledger row
// reads the sum, so the row says what a session's upstream traffic was
// and a hand-on's re-send stands beside Tries (#4456).
type UpBytes struct {
	Wire  int // the bytes that went on the wire, tries summed
	Plain int // the last try's body before compression
	// down is the bytes of the vendor's replies read, tries summed: added
	// as a body is read, which can be on another goroutine than the
	// request's (a stream's pump), so atomic
	down atomic.Int64
	// last is what SentUp last counted, the try's body as HTTP sends it;
	// Socket says that try went over the Responses WebSocket instead
	// (overSocket), which counted what it was sent in its place
	last   int
	Socket bool
	// ws is what the socket was written for that try so far (WroteSocket)
	ws int
	// tally is the gateway's own count of every request's bytes, which
	// each try's are added to as they are to this row's (Traffic)
	tally *TrafficCounter
}

// TrafficCounter is what all of a gateway's requests sent up to their vendors
// and read back, since it started: the bytes their ledger rows sum, counted as
// they go, so a request still streaming is in it already. Read twice a
// moment apart, it is how fast the gateway's upstream traffic flows now.
type TrafficCounter struct{ up, down atomic.Int64 }

// Snapshot returns the current cumulative up and down byte counts.
func (t *TrafficCounter) Snapshot() Traffic {
	return Traffic{Up: t.up.Load(), Down: t.down.Load()}
}

// Traffic is a gateway's bytes up and down so far (TrafficCounter).
type Traffic struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

// CountBytes attaches an UpBytes tracker to ctx, also incrementing tally.
func CountBytes(ctx context.Context, tally *TrafficCounter) context.Context {
	return context.WithValue(ctx, upBytesKey{}, &UpBytes{tally: tally})
}

// addUp adds n bytes sent up to the row's and to the gateway's count.
func (u *UpBytes) addUp(n int) {
	u.Wire += n
	u.tallyUp(n)
}

// tallyUp adds n bytes sent up to the gateway's count alone (Traffic).
func (u *UpBytes) tallyUp(n int) {
	if u.tally != nil && n != 0 {
		u.tally.up.Add(int64(n))
	}
}

type upBytesKey struct{}

// UpBytesOf returns the request's UpBytes tracker from ctx, or nil.
func UpBytesOf(ctx context.Context) *UpBytes {
	u, _ := ctx.Value(upBytesKey{}).(*UpBytes)
	return u
}

// SentUp records that a try went to the vendor: wire is the bytes it sent
// (len(body), or what CodexCompressed left on req), plain is the body before
// that. Read and written on the request's own goroutine — the ledger row
// is assembled after the last try came back — so no lock.
func SentUp(ctx context.Context, wire, plain int) {
	if u := UpBytesOf(ctx); u != nil {
		u.addUp(wire)
		u.Plain = plain
		u.last, u.Socket, u.ws = wire, false, 0
	}
}

// WroteSocket counts a message the Responses WebSocket was sent for the
// try SentUp last counted: a kept socket's delta, or the whole turn on a
// new one.
func WroteSocket(ctx context.Context, n int) {
	if u := UpBytesOf(ctx); u != nil {
		u.ws += n
		u.tallyUp(n)
	}
}

// ToSocket marks that the try SentUp last counted goes to the Responses
// WebSocket, which writes its own messages (WroteSocket) in place of the
// HTTP body: the gateway's count (Traffic) takes that body back at once,
// so a kept socket's turn isn't a burst of the whole conversation in the
// live rate, and gives it again if the turn goes over HTTP after all
// (ToHTTP). The row's own sum is settled once, at the end (SentOnSocket).
func ToSocket(ctx context.Context) {
	if u := UpBytesOf(ctx); u != nil {
		u.tallyUp(-u.last)
	}
}

// ToHTTP records that a try ToSocket took goes over HTTP after all.
func ToHTTP(ctx context.Context) {
	if u := UpBytesOf(ctx); u != nil {
		u.tallyUp(u.last)
	}
}

// SentOnSocket settles that try once the socket is done with it. A turn
// the socket answered (only) sent what the socket was written, not the
// body SentUp counted: #5781's matrix0487 saw 13 MB a row while a kept
// socket was sent the new input alone. One that went over HTTP after
// all sent both.
func SentOnSocket(ctx context.Context, only bool) {
	u := UpBytesOf(ctx)
	if u == nil {
		return
	}
	if only {
		u.Wire += u.ws - u.last
		u.last = u.ws
	} else {
		u.Wire += u.ws
		u.last += u.ws
	}
	u.Socket, u.ws = only, 0
}

// GotDown counts res's body for the request's ledger row as it is read
// (UpBytes.down), and gives res back. A body is counted as Go's client
// hands it over: after the transport undid a gzip it asked for, so a
// gzipped reply counts more than its wire bytes. A 101's body is the
// connection itself and is left as it is.
func GotDown(ctx context.Context, res *http.Response) *http.Response {
	u := UpBytesOf(ctx)
	if u == nil || res == nil || res.Body == nil || res.Body == http.NoBody || res.StatusCode == http.StatusSwitchingProtocols {
		return res
	}
	res.Body = &downCount{ReadCloser: res.Body, u: u}
	return res
}

type downCount struct {
	io.ReadCloser
	u *UpBytes
}

func (d *downCount) Read(b []byte) (int, error) {
	n, err := d.ReadCloser.Read(b)
	d.u.down.Add(int64(n))
	if d.u.tally != nil {
		d.u.tally.down.Add(int64(n))
	}
	return n, err
}

// DownOf is the reply bytes counted so far (UpBytes.down).
func (u *UpBytes) DownOf() int { return int(u.down.Load()) }

// UpParts scales a prompt's body breakdown (all, system, tools, images) to
// the bytes that went on the wire. Returns nil when all <= 0, nothing went,
// or the last try went over a kept socket and sent a delta.
func UpParts(all, system, tools, images int, u *UpBytes) *usage.UpParts {
	if u == nil || u.Wire <= 0 || u.Socket || all <= 0 {
		return nil
	}
	of := func(n int) int { return int(int64(n) * int64(u.Wire) / int64(all)) }
	return &usage.UpParts{System: of(system), Tools: of(tools), Images: of(images)}
}
