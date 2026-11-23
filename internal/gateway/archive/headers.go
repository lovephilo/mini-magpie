package archive

// A call's headers, both ways (usrname1833 on Discord: 查看原始请求和原始响应的
// http头, for debugging what a capture would show): the client's request
// as it reached magpie, and each request magpie sent upstream for it —
// its method and address, the headers it went with, and the status,
// protocol and headers that came back. Recent calls and the Routing page
// open them beside the bodies, and the request archive keeps them.
//
// They cost a request one map copy each way, at most headerTriesMost of
// them: nothing is masked, sorted or written as it goes. The secrets are
// taken out only when they are read (CallHeaders), by what each header is
// (redact.ScrubHeader): Authorization, x-api-key, cookies, any *-Token,
// *-Secret, *-Key a credential is in, and any value that is a Bearer or a
// key. Nothing is kept past the ring's 40 calls but in the archive, which
// keeps them masked, as it keeps everything.

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/redact"
)

// HeaderTriesMost is how many upstream requests a call keeps the headers
// of: the first ones, then a count of the rest.
const HeaderTriesMost = 8

// HeaderLog is one call's headers, as they went: the client's, and each
// upstream request's.
type HeaderLog struct {
	mu    sync.Mutex
	in    http.Header
	tries []headerTry
	more  int
}

// NewHeaderLog constructs a HeaderLog initialized with the client's request headers.
func NewHeaderLog(in http.Header) *HeaderLog {
	return &HeaderLog{in: in.Clone()}
}

type headerTry struct {
	method string
	url    *url.URL
	sent   http.Header
	plugin string // the plugin the request was handed to, "" for a vendor's address
	start  time.Time
	took   time.Duration
	status int
	proto  string
	got    http.Header
	err    string
}

type headerLogKey struct{}

// WithHeaderLog attaches l to ctx so UpstreamBegins records tries against it.
func WithHeaderLog(ctx context.Context, l *HeaderLog) context.Context {
	return context.WithValue(ctx, headerLogKey{}, l)
}

// HeaderLogged gives each request a client makes of the gateway a log of
// its headers, the client's taken now, before a guard takes a key off
// them. A GET (a model list, a page) has none: it is no call.
func HeaderLogged(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			h.ServeHTTP(w, r)
			return
		}
		if _, ok := r.Context().Value(headerLogKey{}).(*HeaderLog); ok {
			h.ServeHTTP(w, r) // a socket's turn, or one handed on inside
			return
		}
		l := NewHeaderLog(r.Header)
		h.ServeHTTP(w, r.WithContext(WithHeaderLog(r.Context(), l)))
	})
}

// HeaderLogOf is the log of the call ctx is for, nil when it keeps none.
func HeaderLogOf(ctx context.Context) *HeaderLog {
	l, _ := ctx.Value(headerLogKey{}).(*HeaderLog)
	return l
}

// UpstreamBegins notes req, about to go out for the call its context is
// for, and is to be told what came back for it. plugin names the plugin
// it is handed to, "" for one sent to its address. Its headers are taken
// now, as they go, before a transport under it can add to them.
func UpstreamBegins(req *http.Request, plugin string) func(*http.Response, error) {
	l := HeaderLogOf(req.Context())
	if l == nil {
		return func(*http.Response, error) {}
	}
	t := headerTry{method: req.Method, url: req.URL, sent: req.Header.Clone(), plugin: plugin, start: time.Now()}
	if t.sent == nil {
		t.sent = http.Header{}
	}
	if req.Host != "" && req.URL != nil && req.Host != req.URL.Host {
		t.sent.Set("Host", req.Host)
	}
	return func(res *http.Response, err error) {
		t.took = time.Since(t.start)
		if err != nil {
			t.err = err.Error()
		} else if res != nil {
			t.status, t.proto, t.got = res.StatusCode, res.Proto, res.Header.Clone()
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if len(l.tries) >= HeaderTriesMost {
			l.more++
			return
		}
		l.tries = append(l.tries, t)
	}
}

// CallHeaders is a call's headers both ways, every secret taken out.
type CallHeaders struct {
	// Request: the client's, as it reached magpie
	Request map[string][]string `json:"request"`
	// Upstream: each request magpie sent for it, in order
	Upstream []UpstreamHeaders `json:"upstream"`
	// More: the upstream requests past the first headerTriesMost, not kept
	More int `json:"more,omitempty"`
}

// UpstreamHeaders is one request magpie sent upstream, and its answer's
// head.
type UpstreamHeaders struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	// Plugin: the plugin it was handed to, which sends it on to its
	// vendor itself, with headers of its own magpie doesn't see
	Plugin   string              `json:"plugin,omitempty"`
	Request  map[string][]string `json:"request"`
	Millis   int64               `json:"ms"`
	Status   int                 `json:"status,omitempty"`
	Proto    string              `json:"proto,omitempty"`
	Response map[string][]string `json:"response,omitempty"`
	Error    string              `json:"error,omitempty"`
}

// Masked returns the call's headers both ways with all secrets scrubbed, or
// nil when l is nil.
func (l *HeaderLog) Masked() *CallHeaders {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	tries := append([]headerTry(nil), l.tries...)
	more := l.more
	l.mu.Unlock()
	// kept as each was answered: shown as each went
	slices.SortStableFunc(tries, func(a, b headerTry) int { return a.start.Compare(b.start) })
	out := &CallHeaders{Request: ScrubHeaders(l.in), Upstream: make([]UpstreamHeaders, 0, len(tries)), More: more}
	for _, t := range tries {
		u := UpstreamHeaders{Method: t.method, URL: ScrubURL(t.url), Plugin: t.plugin, Request: ScrubHeaders(t.sent),
			Millis: t.took.Milliseconds(), Status: t.status, Proto: t.proto, Error: redact.Scrub(t.err)}
		if t.got != nil {
			u.Response = ScrubHeaders(t.got)
		}
		out.Upstream = append(out.Upstream, u)
	}
	return out
}

// ScrubHeaders scrubs secrets from all values in h.
func ScrubHeaders(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for k, vs := range h {
		s := make([]string, len(vs))
		for i, v := range vs {
			s[i] = redact.ScrubHeader(k, v)
		}
		out[k] = s
	}
	return out
}

// ScrubQuery returns a query string with the values of secret-named fields
// (key=, access_token=) and any secret in the others scrubbed.
func ScrubQuery(q string) string {
	vs, err := url.ParseQuery(q)
	if err != nil {
		return redact.Scrub(q)
	}
	for k, v := range vs {
		for i := range v {
			if redact.SecretName(k) {
				v[i] = redact.Scrubbed
			} else {
				v[i] = redact.Scrub(v[i])
			}
		}
	}
	return vs.Encode()
}

// scrubURL is an address with what may be a secret in it taken out: a
// password, a key= in its query, a key in its path.
func ScrubURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	c := *u
	c.User = nil
	c.Path, c.RawPath = redact.Scrub(c.Path), ""
	if c.RawQuery != "" {
		c.RawQuery = ScrubQuery(c.RawQuery)
	}
	c.Fragment, c.RawFragment = "", ""
	return c.String()
}
