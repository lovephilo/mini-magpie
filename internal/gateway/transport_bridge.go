package gateway

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"syscall"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/transport"
	"github.com/lovephilo/mini-magpie/internal/mtls"
	"github.com/lovephilo/mini-magpie/internal/proc"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usageapi"
)

// Package-internal bridge to internal/gateway/transport preserving gateway's
// peer locality, IP allowlist, CORS guard, client IP extraction, HTTPS/TLS/mTLS
// listeners & certificate management, port-holder diagnostics, upstream HTTP
// transport stack, SSRF-guarded fetch client, body-room memory limiter,
// non-API/revoked reply guards, /agent path routing, and listening metadata.
type (
	CertInfo        = transport.CertInfo
	PortHeld        = transport.PortHeld
	Listening       = transport.Listening
	tlsServer       = transport.TLSServer
	tlsListener     = transport.TLSListener
	replayable      = transport.Replayable
	errClosedUnsent = transport.ErrClosedUnsent
	bodyRoomT       = transport.BodyRoom
	bodyFull        = transport.BodyFull
	readCloser      = transport.ReadCloser
)

const (
	AllowIPsEnv       = transport.AllowIPsEnv
	CAPath            = transport.CAPath
	TLSCertEnv        = transport.TLSCertEnv
	TLSKeyEnv         = transport.TLSKeyEnv
	PagePortHeader    = transport.PagePortHeader
	AgentPath         = transport.AgentPath
	ListeningFile     = transport.ListeningFile
	sniffWait         = transport.SniffWait
	closedUnsentWords = transport.ClosedUnsentWords
	bodyRoomFree      = transport.BodyRoomFree
	bodyRoomFloor     = transport.BodyRoomFloor
)

var (
	forwardHeaders    = transport.ForwardHeaders
	errPrivateAddress = transport.ErrPrivateAddress
	privateDialer     = transport.PrivateDialer
	publicClient      = transport.PublicClient()
	htmlStart         = transport.HTMLStart
	bodyRoom          = &transport.BodyRoom{OnWait: noteWait}
)

func FromPagePort(r *http.Request) *http.Request { return transport.FromPagePort(r) }
func viaPagePort(r *http.Request) bool           { return transport.ViaPagePort(r) }
func takePagePort(r *http.Request) *http.Request { return transport.TakePagePort(r) }
func local(r *http.Request) bool                 { return transport.Local(r) }
func proxied(r *http.Request) bool               { return transport.Proxied(r) }
func trustProxy() bool                           { return transport.TrustProxy() }
func callerKeys(r *http.Request) []string        { return transport.CallerKeys(r) }
func managedKey(r *http.Request) bool            { return transport.ManagedKey(r) }
func fromBrowser(r *http.Request) bool           { return transport.FromBrowser(r) }
func loopbackHost(host string) bool              { return transport.LoopbackHost(host) }

func AllowIPs() ([]string, bool)    { return transport.AllowIPs() }
func AllowedFrom(a netip.Addr) bool { return transport.AllowedFrom(a) }
func KeepsOut(list []string, r *http.Request) (string, bool) {
	return transport.KeepsOut(list, r)
}
func AllowGuard(next http.Handler) http.Handler { return transport.AllowGuard(next) }
func peerAddr(r *http.Request) (netip.Addr, bool) {
	return transport.PeerAddr(r)
}
func ownAddr(a netip.Addr) bool { return transport.OwnAddr(a) }
func refuseNotAllowed(w http.ResponseWriter, r *http.Request) bool {
	return transport.RefuseNotAllowed(w, r, func(w http.ResponseWriter, status int, msg string) {
		writeError(w, provider.Chat, status, msg)
	})
}

func clientIP(r *http.Request) string                    { return transport.ClientIP(r) }
func withoutClientIPs(l usageapi.Ledger) usageapi.Ledger { return transport.WithoutClientIPs(l) }

func HTTPSOn() bool                                        { return transport.HTTPSOn() }
func FromThisComputer(r *http.Request) bool                { return transport.FromThisComputer(r) }
func ImportedFiles() (cert, key string)                    { return transport.ImportedFiles() }
func ImportCert(files ...[]byte) error                     { return transport.ImportCert(files...) }
func RemoveImportedCert() error                            { return transport.RemoveImportedCert() }
func ServedCert() (CertInfo, error)                        { return transport.ServedCert() }
func CA() (pemBytes []byte, fingerprint string, err error) { return transport.CA() }
func Fingerprint(der []byte) string                        { return transport.Fingerprint(der) }
func caFileOpen(r *http.Request) bool                      { return transport.CAFileOpen(r) }
func (s *Server) caFile(w http.ResponseWriter, r *http.Request) {
	transport.ServeCAFile(w, r)
}

func TLSFiles() (cert, key string)                   { return transport.TLSFiles() }
func TLSOn() bool                                    { return transport.TLSOn() }
func Scheme() string                                 { return transport.Scheme() }
func SetTLS(cert, key string) error                  { return transport.SetTLS(cert, key) }
func CheckTLS() error                                { return transport.CheckTLS() }
func TLSSummary() string                             { return transport.TLSSummary() }
func ServeTLS(ln net.Listener) (net.Listener, error) { return transport.ServeTLS(ln) }
func tlsConfig() (*tlsServer, error)                 { return transport.TLSConfig() }
func serverTLS() (*tlsServer, error)                 { return transport.ServerTLS() }
func newTLSListener(ln net.Listener, serve *tlsServer) *tlsListener {
	return transport.NewTLSListener(ln, serve)
}

func MTLSOn() bool                           { return transport.MTLSOn() }
func MTLSStore() mtls.Store                  { return transport.MTLSStore() }
func NeedsClientCert(r *http.Request) string { return transport.NeedsClientCert(r) }
func ClientCertGuard(next http.Handler) http.Handler {
	return transport.ClientCertGuard(next)
}
func ownAddress(r *http.Request) bool         { return transport.OwnAddress(r) }
func clientCertAdmitted(r *http.Request) bool { return transport.ClientCertAdmitted(r) }
func mtlsRefuses(r *http.Request) string      { return transport.MTLSRefuses(r) }
func refuseWithoutClientCert(w http.ResponseWriter, r *http.Request) bool {
	return transport.RefuseWithoutClientCert(w, r)
}

func corsGuard(next http.Handler) http.Handler {
	return transport.CORSGuard(transport.CORSConfig{
		SessionHeader: SessionHeader,
		SiteOrigin:    siteOrigin,
		WriteError: func(w http.ResponseWriter, status int, msg string) {
			writeError(w, provider.Chat, status, msg)
		},
	}, next)
}
func corsAllowed(origin string) bool     { return transport.CORSAllowed(origin) }
func corsPreflight(r *http.Request) bool { return transport.CORSPreflight(r) }
func keyedCaller(r *http.Request) bool   { return transport.KeyedCaller(r) }
func hostPort(hp, scheme string) string  { return transport.HostPort(hp, scheme) }
func foreignPage(r *http.Request, origin string) bool {
	return transport.ForeignPage(r, origin, siteOrigin)
}
func localhostSubdomain(origin string) bool { return transport.LocalhostSubdomain(origin) }

func LastHeld() *PortHeld          { return transport.LastHeld() }
func ClearHeld()                   { transport.ClearHeld() }
func NoteHeld() (PortHeld, bool)   { return transport.NoteHeld(Port()) }
func addrInUse(err error) bool     { return transport.AddrInUse(err) }
func sameProgram(a, b string) bool { return transport.SameProgram(a, b) }
func whoHolds(ctx context.Context, port string,
	holder func(context.Context, int) (proc.Holder, bool),
	serves func(context.Context, int) bool) (PortHeld, bool) {
	return transport.WhoHolds(ctx, port, holder, serves)
}

func upstreamTransport() http.RoundTripper {
	return transport.NewUpstream(transport.UpstreamConfig{
		WrapSocket: func(rt http.RoundTripper) http.RoundTripper { return newCodexSocket(rt) },
		IsDraw: func(ctx context.Context) bool {
			_, ok := drawWaitOf(ctx)
			return ok
		},
		IsRegionError: func(b []byte) bool {
			return regionWords.Match(wordsOf(b))
		},
	})
}

func vendorTransport(wait time.Duration) *http.Transport {
	return transport.VendorTransport(wait)
}

func plainVendorTransport(wait time.Duration) *http.Transport {
	return transport.PlainVendorTransport(wait)
}

func PublicClient() *http.Client                    { return transport.PublicClient() }
func vendorClient(p provider.Provider) *http.Client { return transport.VendorClient(p) }
func hostOf(u string) string                        { return transport.HostOf(u) }
func publicAddr(a netip.Addr) bool                  { return transport.PublicAddr(a) }
func allowFor(also []string) transport.FetchAllow   { return transport.AllowFor(also) }

func bodyRoomSize() (int64, string)              { return transport.BodyRoomSize() }
func memLimit(goos, root string) (int64, string) { return transport.MemLimit(goos, root) }
func memOwn() bool                               { return transport.MemOwn() }

func notAnAPIReply(res *http.Response, name string) *http.Response {
	return transport.NotAnAPIReply(res, name)
}
func eventsStart(head []byte) bool     { return transport.EventsStart(head) }
func clipRunes(s string, n int) string { return transport.ClipRunes(s, n) }

func revokedReply(req *http.Request, why string) *http.Response {
	return transport.RevokedReply(req, why)
}
func noteSignIn(ctx context.Context, a *provider.Account, req *http.Request, res *http.Response) {
	transport.NoteSignIn(ctx, a, req, res)
}

func AgentURL(gw, id string) string               { return transport.AgentURL(gw, id) }
func takeAgentPath(r *http.Request) *http.Request { return transport.TakeAgentPath(r) }
func pathAgent(r *http.Request) string            { return transport.PathAgent(r) }

func ListeningPath() string              { return transport.ListeningPath() }
func ReadListening() (Listening, bool)   { return transport.ReadListening() }
func recordListening(addr net.Addr)      { transport.RecordListening(addr, Serves, Version) }
func ownListening(addr string) Listening { return transport.OwnListening(addr, Serves, Version) }
func forgetListening()                   { transport.ForgetListening() }
func reusePort(network, address string, c syscall.RawConn) error {
	return transport.ReusePort(network, address, c)
}

// ClientURL is where a command run on this computer reaches the running
// gateway. MAGPIE_ADDR, when the command has it, is the user's word.
// Without it, the address the running gateway wrote down (ListeningFile)
// is used when that process answers there as itself; else URL, the port in
// Settings. Only the gateway itself listens by URL; every client asks here.
func ClientURL() string {
	if os.Getenv("MAGPIE_ADDR") != "" {
		return URL()
	}
	if l, ok := ReadListening(); ok {
		u := transport.LoopbackURL(l.Addr)
		// the same place: nothing to ask (the statusline runs on every message)
		if u == URL() || ServedAt(u).Pid == l.Pid {
			return u
		}
	}
	return URL()
}
