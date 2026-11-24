package transport

import (
	"context"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/access"
)

// PagePortHeader marks a request `magpie web`'s page port handed to the
// gateway (FromPagePort). The page's port is the one put behind a proxy
// or a forward, and a raw TCP forward (frp's tcp, ssh -R, socat) or a
// proxy that adds no forwarding header reaches it from loopback with
// nothing to tell it from an agent here. So no request through it is
// local: each is judged as one from another machine, answered only while
// magpie is shared and with an enabled gateway key, whatever peer, Host
// or browser marks it has, and MAGPIE_TRUST_PROXY doesn't change that
// (reported privately by Coffemon).
const PagePortHeader = "X-Magpie-Page-Port"

// pagePort is the context key of a request the page's port handed over.
type pagePort struct{}

// FromPagePort is r marked as handed over by the page's port: for the
// gateway this process serves (Front), or the header toGateway passes on.
func FromPagePort(r *http.Request) *http.Request {
	r = r.Clone(r.Context())
	r.Header.Set(PagePortHeader, "1")
	return r
}

// ViaPagePort: r came through `magpie web`'s page port (FromPagePort).
func ViaPagePort(r *http.Request) bool {
	ok, _ := r.Context().Value(pagePort{}).(bool)
	return ok || r.Header.Get(PagePortHeader) != ""
}

// TakePagePort moves the page port's mark from r's headers into its
// context, so nothing passes the header on to a vendor.
func TakePagePort(r *http.Request) *http.Request {
	if r.Header.Get(PagePortHeader) == "" {
		return r
	}
	r = r.WithContext(context.WithValue(r.Context(), pagePort{}, true))
	r.Header = r.Header.Clone()
	r.Header.Del(PagePortHeader)
	return r
}

// Local is a request from this computer: one that reached the gateway on
// loopback, wasn't passed on by a proxy or tunnel running here, and didn't
// come through `magpie web`'s page port (ViaPagePort).
func Local(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() && !Proxied(r) && !ViaPagePort(r)
}

// ForwardHeaders are what a proxy or tunnel adds to a request it passes
// on: cloudflared (Cf-Connecting-IP, and X-Forwarded-For beside it),
// ngrok, Tailscale serve and funnel, frp's and Caddy's and nginx's HTTP
// proxies. An agent calling magpie sends none of them.
var ForwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Real-IP", "Cf-Connecting-IP", "True-Client-IP", "Tailscale-User-Login"}

// Proxied: the request came to loopback through a proxy or tunnel on this
// computer (#1022, znjhahaha: a Cloudflare Tunnel to 127.0.0.1:3425), so it
// is someone else's, from wherever the proxy reaches, and is treated as
// from another machine: answered only while magpie is shared, with an
// enabled gateway key. MAGPIE_TRUST_PROXY=1 says a proxy here signs its
// clients in itself, and keeps what it forwards local, as before.
func Proxied(r *http.Request) bool {
	if TrustProxy() {
		return false
	}
	return slices.ContainsFunc(ForwardHeaders, func(h string) bool { return r.Header.Get(h) != "" })
}

// TrustProxy reports whether MAGPIE_TRUST_PROXY is enabled.
func TrustProxy() bool {
	v, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("MAGPIE_TRUST_PROXY")))
	return v
}

// CallerKeys extracts every non-empty distinct API key carried on r
// (Authorization: Bearer, x-api-key, x-goog-api-key, ?key=).
func CallerKeys(r *http.Request) []string {
	var out []string
	add := func(v string) {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	a := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(a) >= 7 && strings.EqualFold(a[:7], "Bearer ") {
		a = a[7:]
	} else if strings.EqualFold(a, "Bearer") {
		a = ""
	}
	add(a)
	for _, h := range []string{"x-api-key", "x-goog-api-key"} {
		add(r.Header.Get(h))
	}
	add(r.URL.Query().Get("key"))
	return out
}

// ManagedKey: the request carries a named gateway key's form (sk-magpie-…),
// or a key's own value a user gave it, in any of the places a key is read.
func ManagedKey(r *http.Request) bool {
	return slices.ContainsFunc(CallerKeys(r), access.Named)
}

// FromBrowser reports whether the request carries headers a browser puts on
// every request and a page's script cannot remove.
func FromBrowser(r *http.Request) bool {
	return r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" ||
		r.Header.Get("Sec-Fetch-Mode") != "" || strings.HasPrefix(r.UserAgent(), "Mozilla/")
}

// LoopbackHost reports whether a Host header names this computer: localhost or
// a loopback address, with or without a port.
func LoopbackHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
