package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/stream"
	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/netproxy"
)

var upstreamTLSHook hook.Slot[*tls.Config]

// UpstreamTLS returns the TLS config used for dialing upstream vendors
// (nil uses the system roots).
func UpstreamTLS() *tls.Config {
	cfg, _ := upstreamTLSHook.Get()
	return cfg
}

// SetUpstreamTLS overrides the TLS config for dialing upstream vendors
// (for tests trusting a local server) and returns a restore function.
func SetUpstreamTLS(cfg *tls.Config) (restore func()) {
	return upstreamTLSHook.Set(cfg)
}

// UpstreamConfig supplies gateway-level hooks for NewUpstream.
type UpstreamConfig struct {
	// WrapSocket wraps the non-drawing transports with WebSocket handling
	// (Codex/Responses), if non-nil.
	WrapSocket func(http.RoundTripper) http.RoundTripper
	// IsDraw reports whether a request is an image drawing request that
	// should bypass the default header wait timeout.
	IsDraw func(context.Context) bool
	// IsRegionError reports whether an error response body indicates a
	// per-edge regional refusal whose idle connections should be dropped.
	IsRegionError func([]byte) bool
}

// NewUpstream builds the gateway's transport to upstream vendors.
func NewUpstream(cfg UpstreamConfig) http.RoundTripper {
	wrapSock := cfg.WrapSocket
	if wrapSock == nil {
		wrapSock = func(rt http.RoundTripper) http.RoundTripper { return rt }
	}
	wait := UpstreamHeaderWait()
	return DrawsApart{
		Any:     wrapSock(Replayable{FreshAfterRegion(stream.NewStallGuard(netproxy.Dispatch(VendorTransport(wait))), cfg.IsRegionError)}),
		Draws:   Replayable{FreshAfterRegion(stream.NewStallGuard(netproxy.Dispatch(VendorTransport(0))), cfg.IsRegionError)},
		Uploads: wrapSock(Replayable{FreshAfterRegion(stream.NewStallGuard(netproxy.Dispatch(UploadTransport(wait))), cfg.IsRegionError)}),
		Slow:    new(atomic.Int64),
		IsDraw:  cfg.IsDraw,
	}
}

// upstreamHeaderWait is how long a vendor is given to begin answering a
// request that isn't a drawing (in ns; 0 uses default 10m).
var upstreamHeaderWait atomic.Int64

// UpstreamHeaderWait returns the response header timeout for non-drawing
// upstream requests.
func UpstreamHeaderWait() time.Duration {
	if d := time.Duration(upstreamHeaderWait.Load()); d > 0 {
		return d
	}
	return 10 * time.Minute
}

// SetUpstreamHeaderWait overrides the upstream response header wait (for
// tests) and returns a restore function.
func SetUpstreamHeaderWait(d time.Duration) (restore func()) {
	prev := upstreamHeaderWait.Swap(int64(d))
	return func() { upstreamHeaderWait.Store(prev) }
}

// uploadBytes is the body size from which a request goes to a vendor over
// a connection the read-idle ping does not watch: on an uplink under about
// 3KB/s a body this big is still being delivered when the ping is due
// (netproxy.PingAfter), and the ping's answer can only come back after the
// last byte, behind the body it was queued behind (netproxy.PingWait after
// it). #3909 sent a 175k-token turn, ~680KB, on a 2-10KB/s uplink.
var uploadBytes int64 = 64 << 10

// slowFor is how long, after a large body's connection was dropped for
// a lost ping, the large bodies after it skip the ping and its lost try.
var slowFor = 30 * time.Minute

// uploadStall is how long a request's write may put no bytes on its
// connection before that connection is given up on: what the read-idle
// ping cannot tell apart from a body still being delivered.
var uploadStall = time.Minute

// VendorTransport is a transport to the vendors that gives one wait to
// begin answering, none for 0: the request's context then bounds it.
// A silent HTTP/2 connection is pinged and dropped (#2843), by a health
// check that doesn't ping a vendor still thinking into ending the
// connection (netproxy.CalmHTTP2).
func VendorTransport(wait time.Duration) *http.Transport {
	t := PlainVendorTransport(wait)
	netproxy.CalmHTTP2(t)
	return t
}

func PlainVendorTransport(wait time.Duration) *http.Transport {
	return &http.Transport{
		Proxy:                 netproxy.Func,
		ResponseHeaderTimeout: wait,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       UpstreamTLS(),
	}
}

// UploadTransport is VendorTransport for a request whose body may still be
// under way when the connection has had no frame for a while: an HTTP/2
// ping is written behind that body's own DATA, so its answer comes only
// after the last byte a slow uplink is still delivering, and the health
// check closed a connection that was working (#3909). No ping here; a
// write that moves no bytes ends the connection (WriteByteTimeout), and a
// vendor that never begins answering is ended by the response header wait.
func UploadTransport(wait time.Duration) *http.Transport {
	t := PlainVendorTransport(wait)
	t.HTTP2 = &http.HTTP2Config{WriteByteTimeout: uploadStall}
	return t
}

// uploading says r's body can outlast the vendor's silence: one of a
// length nobody stated (written as it is read), or one over uploadBytes.
func uploading(r *http.Request) bool {
	return r.Body != nil && r.Body != http.NoBody &&
		(r.ContentLength < 0 || r.ContentLength >= uploadBytes)
}

// DrawsApart sends a drawing's request through Draws, every other through
// Any, but for a large body (uploading) on an uplink found slow: through
// Uploads.
type DrawsApart struct {
	Any, Draws, Uploads http.RoundTripper
	// Slow is when the uplink was last found slow, in Unix nanoseconds.
	Slow   *atomic.Int64
	IsDraw func(context.Context) bool
}

func (t DrawsApart) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.IsDraw != nil && t.IsDraw(r.Context()) {
		return t.Draws.RoundTrip(r)
	}
	if !uploading(r) || t.Slow == nil {
		return t.Any.RoundTrip(r)
	}
	if time.Since(time.Unix(0, t.Slow.Load())) < slowFor {
		return t.Uploads.RoundTrip(r)
	}
	res, err := t.Any.RoundTrip(r)
	if err == nil || !lostPing(err) || r.GetBody == nil || r.Context().Err() != nil {
		return res, err
	}
	body, gerr := r.GetBody()
	if gerr != nil {
		return nil, err
	}
	t.Slow.Store(time.Now().UnixNano())
	again := r.Clone(r.Context())
	again.Body = body
	return t.Uploads.RoundTrip(again)
}

// lostPing says err is Go's HTTP/2 transport closing a connection whose
// health ping went unanswered (closeForLostPing).
func lostPing(err error) bool {
	return strings.Contains(err.Error(), "http2: client connection lost")
}

// replayable lets Go's transport send a request again, at once and on a new
// connection, when the kept-alive connection it went out on turns out to
// be dropped: written into, and closed before a byte of a reply ("EOF",
// "write: broken pipe"). Go does so only for a request it may replay — a
// GET, or one marked idempotent — and only on a reused connection, so a
// POST to a vendor failed as a 502 and was asked again after a pause, each
// pause on a connection a proxy or the vendor's front had dropped while
// idle (#2136: Pi's Codex turn through Clash, "write: broken pipe" then
// "EOF", 14.5s before the third try). The mark is an X-Idempotency-Key with
// no value, which Go reads and never sends: the vendor sees the request as
// before. magpie already asked the same request again after these errors,
// so nothing is sent that wasn't before, only sooner.
type Replayable struct{ http.RoundTripper }

// RoundTrip sends req, marked so. A new connection closed by the far side
// as soon as it opened — right after the TLS handshake, while the request
// was being written — Go gives up on at once, as it isn't a kept-alive
// one: "write tcp …: use of closed network connection". The vendor never
// had the whole request, so it is sent again on another new connection,
// after a moment, up to UnsentAgain times (dealyang_ on X: a Codex turn through a TUN proxy's
// fake IP, 198.18.0.17, failed with it on every reconnect). When the
// reader saw the close before the write began, as on a busy machine, Go
// says only "EOF"; that too goes again, as long as the request's write
// had not finished (#5519). Still closed,
// the error says why (ErrClosedUnsent), and the routing rests nobody for
// it (failProxy).
func (t Replayable) RoundTrip(req *http.Request) (*http.Response, error) {
	_, marked := req.Header["Idempotency-Key"]
	if _, ok := req.Header["X-Idempotency-Key"]; ok {
		marked = true
	}
	r := req
	if !marked && req.Method != http.MethodGet && req.Method != http.MethodHead &&
		(req.Body == nil || req.Body == http.NoBody || req.GetBody != nil) {
		// a copy, as a RoundTripper leaves its caller's request as it was
		r = req.Clone(req.Context())
		r.Header["X-Idempotency-Key"] = nil
	}
	delays := UnsentAgain()
	for n := 0; ; n++ {
		var fresh, h2, wrote atomic.Bool
		trace := &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
			fresh.Store(!i.Reused)
			if tc, ok := i.Conn.(interface{ ConnectionState() tls.ConnectionState }); ok {
				h2.Store(tc.ConnectionState().NegotiatedProtocol == "h2")
			}
		}, WroteRequest: func(i httptrace.WroteRequestInfo) {
			wrote.Store(i.Err == nil)
		}}
		try := r.WithContext(httptrace.WithClientTrace(r.Context(), trace))
		res, err := t.RoundTripper.RoundTrip(try)
		if err == nil || !fresh.Load() || h2.Load() || req.Context().Err() != nil ||
			!closedBeforeSent(err) && (wrote.Load() || !endedUnwritten(err)) {
			return res, err
		}
		if n >= len(delays) || (r.Body != nil && r.Body != http.NoBody && r.GetBody == nil) {
			return nil, ErrClosedUnsent{Err: err, Tries: n + 1}
		}
		select {
		case <-req.Context().Done():
			return nil, err
		case <-time.After(delays[n]):
		}
		again := r.Clone(r.Context())
		if r.GetBody != nil {
			body, gerr := r.GetBody()
			if gerr != nil {
				return nil, err
			}
			again.Body = body
		}
		r = again
	}
}

var defaultUnsentAgain = []time.Duration{250 * time.Millisecond, time.Second}
var unsentAgainHook hook.Slot[[]time.Duration]

// UnsentAgain returns the backoff delays before retrying an unsent closed
// connection.
func UnsentAgain() []time.Duration {
	if d, ok := unsentAgainHook.Get(); ok {
		return d
	}
	return defaultUnsentAgain
}

// SetUnsentAgain overrides the unsent-closed retry delays (for tests) and
// returns a restore function.
func SetUnsentAgain(delays []time.Duration) (restore func()) {
	return unsentAgainHook.Set(delays)
}

// closedBeforeSent says err is Go's HTTP/1.1 transport failing to write
// the request: the far side had closed the connection, so the write found
// it closed by the reader ("use of closed network connection") or broken
// ("broken pipe", "connection reset by peer"). The request never went out
// whole, so the vendor had no request to act on; a reply the vendor sent
// before closing is a reply, and a connection ending after the whole
// request went out is a read error, never sent again here. (Go's
// "nothing written" doesn't hold over TLS: a server had read 1186 bytes
// of a request Go called unwritten.) A TLS connection the reader closed
// first fails the write with a bare net.ErrClosed; the reader's own end is
// "EOF" or a read error, read by endedUnwritten. A close the reader saw
// before the request was handed to the connection is Go's
// errServerClosedIdle (seen on Windows).
func closedBeforeSent(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "write" || errors.Is(err, net.ErrClosed) ||
		strings.Contains(err.Error(), "http: server closed idle connection")
}

// endedUnwritten says err is the reader's end of a connection the far
// side closed — "EOF", or a read error such as a reset — which counts as
// closed before sent only while the request's write had not finished
// (no WroteRequest without an error): on a busy machine Go's write
// goroutine may not have run yet when a proxy's close right after the
// handshake arrives, so the reader sees the end first and Go returns a
// bare "EOF", not a write error (#5519). Once the whole request was
// written, the same end may follow a vendor that read and acted on it,
// and it is never sent again here.
func endedUnwritten(err error) bool {
	var op *net.OpError
	return errors.Is(err, io.EOF) || errors.As(err, &op) && op.Op == "read" && !op.Timeout()
}

// ErrClosedUnsent is a request's error once every new connection it was
// tried on was closed before the whole of it was sent: what went wrong and
// where to look, read by failure as nobody's fault (ClosedUnsentWords).
type ErrClosedUnsent struct {
	Err   error
	Tries int
}

func (e ErrClosedUnsent) Error() string {
	return fmt.Sprintf("%v (%s, %d times: the connection was closed by the network or a proxy before the whole request was sent, so the vendor had nothing to act on; check the proxy or VPN this computer goes through)", e.Err, ClosedUnsentWords, e.Tries)
}

func (e ErrClosedUnsent) Unwrap() error { return e.Err }

// ClosedUnsentWords mark ErrClosedUnsent in a failure's message.
const ClosedUnsentWords = "closed before sent"

// RegionFresh drops the kept-alive connections of next once a vendor has
// refused a request on one of them for where it comes from.
type RegionFresh struct {
	next     http.RoundTripper
	pending  *atomic.Bool
	isRegion func([]byte) bool
}

func FreshAfterRegion(next http.RoundTripper, isRegion func([]byte) bool) RegionFresh {
	return RegionFresh{next: next, pending: new(atomic.Bool), isRegion: isRegion}
}

func (t RegionFresh) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.pending.CompareAndSwap(true, false) {
		t.CloseIdleConnections()
	}
	res, err := t.next.RoundTrip(r)
	if err != nil || res.StatusCode < 400 || res.Body == nil || res.Body == http.NoBody || t.isRegion == nil {
		return res, err
	}
	res.Body = &regionWatch{ReadCloser: res.Body, t: t}
	return res, nil
}

// CloseIdleConnections closes next's, where it keeps any.
func (t RegionFresh) CloseIdleConnections() {
	if c, ok := t.next.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// regionWatchBytes is how much of a failed reply's body regionWatch keeps
// to read the refusal's words from: an error's words come first.
const regionWatchBytes = 8 << 10

// regionWatch is a failed reply's body, its first bytes kept: once it is
// read to its end or closed, a region refusal in them has the
// connections dropped (RegionFresh).
type regionWatch struct {
	io.ReadCloser
	t    RegionFresh
	mu   sync.Mutex
	head []byte
	done bool
}

func (b *regionWatch) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := regionWatchBytes - len(b.head); room > 0 && n > 0 {
		b.head = append(b.head, p[:min(n, room)]...)
	}
	if err == io.EOF && !b.done && b.t.isRegion(b.head) {
		// HTTP/1.1 puts the connection back as the body ends, before any
		// Close: the next request through the transport finds it gone
		b.t.pending.Store(true)
	}
	return n, err
}

func (b *regionWatch) Close() error {
	err := b.ReadCloser.Close()
	b.mu.Lock()
	refused := !b.done && b.t.isRegion(b.head)
	b.done = true
	b.mu.Unlock()
	if refused {
		// the stream is over once Close returns: its connection is idle,
		// unless another request is on it
		b.t.pending.Store(true)
		b.t.CloseIdleConnections()
	}
	return err
}
