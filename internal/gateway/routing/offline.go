package routing

// A connection that fails because this computer has no network says
// nothing of the provider (usrname1833 on Discord: offline, a routing
// group's providers failed one after another, each rested, and the first
// stayed behind the others once the network was back). When a request
// never got a reply — a name that didn't resolve, a connection that
// couldn't be made — and nothing has answered magpie lately, the network
// is asked: no interface up with an address means none, and otherwise
// the other providers' hosts are dialled, and none taking the connection
// means this computer can't reach the network. Then the next one is
// asked, and nobody rests or is counted, as for a proxy that is down
// (failProxy). One provider failing to connect while another's host
// takes a connection, or any reply came in the last moments, is still
// that provider's failure, and rests it as before.

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// connFailed is the error Go (and Bun, for a plugin's fetch) gives when no
// connection was made: a name that didn't resolve, no route, refused, a
// dial or TLS handshake that timed out. A proxy that is down (proxyDown)
// is told apart before it.
var connFailed = lazyre.New(`dial tcp |dial udp |lookup [^ ]+|TLS handshake timeout|network is unreachable|no route to host|Unable to connect|ConnectionRefused|FailedToOpenSocket|ENOTFOUND|EAI_AGAIN|ECONNREFUSED|ENETUNREACH|EHOSTUNREACH`)

// lastHeard is when any upstream last answered, as unix nanoseconds.
var lastHeard atomic.Int64

// heardFresh is how long a reply from anywhere says the network is up.
const heardFresh = 15 * time.Second

// HeardNet notes a reply from an upstream: whatever it said, the network
// reached it.
func HeardNet() { lastHeard.Store(time.Now().UnixNano()) }

// ResetOffline clears cached offline verdicts and the last-heard timestamp (for tests).
func ResetOffline() {
	lastHeard.Store(0)
	offlineSeen.Lock()
	offlineSeen.at, offlineSeen.off = time.Time{}, false
	offlineSeen.Unlock()
}

// offlineKeep is how long a verdict on the network is kept: the failures
// of one request's members, and of the requests beside it, ask once.
const offlineKeep = 5 * time.Second

// offlineDial is how long one dial of another provider's host is waited for.
var offlineDial = 2 * time.Second

var offlineSeen = struct {
	sync.Mutex
	at   time.Time
	off  bool
	busy chan struct{} // closed when the network being asked now is known
}{}

var (
	hasNetworkHook hook.Slot[func() bool]
	nearHostHook   hook.Slot[func(string) bool]
	dialHostHook   hook.Slot[func(context.Context, string) error]
)

// SetHasNetwork overrides the local-interface probe for tests and returns a restore function.
func SetHasNetwork(fn func() bool) func() { return hasNetworkHook.Set(fn) }

// SetNearHost overrides the loopback/local host filter for tests and returns a restore function.
func SetNearHost(fn func(string) bool) func() { return nearHostHook.Set(fn) }

// SetDialHost overrides the TCP probe dialer for tests and returns a restore function.
func SetDialHost(fn func(context.Context, string) error) func() { return dialHostHook.Set(fn) }

func hasNetwork() bool {
	if fn, ok := hasNetworkHook.Get(); ok {
		return fn()
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return true
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagRunning == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return true
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
				return true
			}
		}
	}
	return false
}

func nearHost(host string) bool {
	if fn, ok := nearHostHook.Get(); ok {
		return fn(host)
	}
	h := strings.ToLower(host)
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || !strings.Contains(h, ".") && !strings.Contains(h, ":") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}

func dialHost(ctx context.Context, hostport string) error {
	if fn, ok := dialHostHook.Get(); ok {
		return fn(ctx, hostport)
	}
	c, err := (&net.Dialer{Timeout: offlineDial}).DialContext(ctx, "tcp", hostport)
	if err == nil {
		c.Close()
	}
	return err
}

// hostsOf is the host:port each of p's base URLs is at.
func hostsOf(p provider.Provider) []string {
	var out []string
	for _, b := range []string{p.Chat, p.Responses, p.Anthropic, p.Gemini} {
		u, err := url.Parse(b)
		if err != nil || u.Hostname() == "" {
			continue
		}
		port := u.Port()
		if port == "" {
			port = "443"
			if u.Scheme == "http" {
				port = "80"
			}
		}
		out = append(out, net.JoinHostPort(u.Hostname(), port))
	}
	return out
}

// OtherHosts is up to three hosts of providers other than p, reached
// directly as p was, that tell whether the network is up: not p's own,
// nor one reached through a proxy or at addresses of the user's choosing
// (Resolve: dialled by name here, it may not resolve on a managed
// network that works), nor a near one.
func OtherHosts(p provider.Provider) []string {
	own := map[string]bool{}
	for _, h := range hostsOf(p) {
		own[h] = true
	}
	var out []string
	for _, o := range provider.All() {
		if o.ID == p.ID || o.Proxy != "" || len(o.Resolve) > 0 {
			continue
		}
		for _, h := range hostsOf(o) {
			host, _, _ := net.SplitHostPort(h)
			if own[h] || nearHost(host) || slices.Contains(out, h) {
				continue
			}
			out = append(out, h)
			if len(out) == 3 {
				return out
			}
		}
	}
	return out
}

// reachesNone dials hosts at once and says none took the connection.
func reachesNone(hosts []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), offlineDial+time.Second)
	defer cancel()
	ok := make(chan bool, len(hosts))
	for _, h := range hosts {
		go func() { ok <- dialHost(ctx, h) == nil }()
	}
	for range hosts {
		if <-ok {
			return false
		}
	}
	return true
}

// OfflineFailure says the failure on p, status and body, is this
// computer having no network: no connection was made, nothing answered
// lately, and the network is down or reaches none of the other providers.
// With no other provider to ask, and an interface up, it is p's.
func OfflineFailure(p provider.Provider, status int, body []byte, isProxyDown bool) bool {
	if status != http.StatusBadGateway || isProxyDown || !connFailed.Match(body) {
		return false
	}
	if time.Since(time.Unix(0, lastHeard.Load())) < heardFresh {
		return false
	}
	for {
		offlineSeen.Lock()
		if time.Since(offlineSeen.at) < offlineKeep {
			off := offlineSeen.off
			offlineSeen.Unlock()
			return off
		}
		if wait := offlineSeen.busy; wait != nil {
			offlineSeen.Unlock()
			<-wait
			continue
		}
		done := make(chan struct{})
		offlineSeen.busy = done
		offlineSeen.Unlock()
		off := !hasNetwork()
		if !off {
			hosts := OtherHosts(p)
			off = len(hosts) > 0 && reachesNone(hosts)
		}
		offlineSeen.Lock()
		offlineSeen.at, offlineSeen.off, offlineSeen.busy = time.Now(), off, nil
		offlineSeen.Unlock()
		close(done)
		return off
	}
}
