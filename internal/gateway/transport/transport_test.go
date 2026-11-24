package transport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/proc"
	"github.com/lovephilo/mini-magpie/internal/usageapi"
)

func TestPeerLocalityAndCallerKeys(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	r.RemoteAddr = "127.0.0.1:41234"
	if !Local(r) {
		t.Fatal("loopback request should be local")
	}
	if FromBrowser(r) {
		t.Fatal("plain request should not be FromBrowser")
	}
	r.Header.Set("Sec-Fetch-Mode", "cors")
	if !FromBrowser(r) {
		t.Fatal("Sec-Fetch-Mode request should be FromBrowser")
	}
	if !LoopbackHost("localhost:3425") || !LoopbackHost("[::1]:3425") || LoopbackHost("evil.localhost:3425") {
		t.Fatal("LoopbackHost mismatch")
	}
	if got := ClientIP(r); got != "127.0.0.1" {
		t.Fatalf("ClientIP = %q, want 127.0.0.1", got)
	}

	r.Header.Set("X-Forwarded-For", "203.0.113.5")
	if !Proxied(r) || Local(r) {
		t.Fatal("forwarded request should be proxied and non-local")
	}

	r2 := FromPagePort(httptest.NewRequest(http.MethodGet, "/v1/models", nil))
	r2.RemoteAddr = "127.0.0.1:41235"
	if !ViaPagePort(r2) || Local(r2) {
		t.Fatal("page-port request should be non-local")
	}
	r2 = TakePagePort(r2)
	if r2.Header.Get(PagePortHeader) != "" || !ViaPagePort(r2) {
		t.Fatal("TakePagePort should move header to context")
	}

	rk := httptest.NewRequest(http.MethodGet, "/v1/models?key=k3", nil)
	rk.Header.Set("Authorization", "Bearer k1")
	rk.Header.Set("x-api-key", "k2")
	keys := CallerKeys(rk)
	if strings.Join(keys, ",") != "k1,k2,k3" {
		t.Fatalf("CallerKeys = %v", keys)
	}

	row := usageapi.Row{}
	row.ClientIP = "10.0.0.1"
	ledger := WithoutClientIPs(usageapi.Ledger{Rows: []usageapi.Row{row}})
	if ledger.Rows[0].ClientIP != "" {
		t.Fatalf("WithoutClientIPs kept ClientIP: %q", ledger.Rows[0].ClientIP)
	}
}

func TestAllowListAndGuard(t *testing.T) {
	t.Setenv(AllowIPsEnv, "192.168.1.0/24")
	if !AllowedFrom(netip.MustParseAddr("127.0.0.1")) {
		t.Fatal("loopback must always be allowed")
	}
	if !AllowedFrom(netip.MustParseAddr("192.168.1.42")) {
		t.Fatal("CIDR member should be allowed")
	}
	if AllowedFrom(netip.MustParseAddr("198.51.100.7")) {
		t.Fatal("outside IP should be denied")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.7:5000"
	AllowGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("AllowGuard status = %d, want 403", rec.Code)
	}
}

func TestCORSGuardBlocksForeignPages(t *testing.T) {
	t.Cleanup(SetWebviewOS("darwin"))
	if !LocalhostSubdomain("http://evil.localhost:3000") {
		t.Fatal("expected *.localhost to require key on darwin")
	}
	t.Cleanup(SetWebviewOS("windows"))
	if LocalhostSubdomain("http://tauri.localhost") {
		t.Fatal("expected tauri.localhost exempt on windows")
	}

	var gotStatus int
	h := CORSGuard(CORSConfig{
		SessionHeader: "X-Magpie-Session",
		WriteError: func(w http.ResponseWriter, status int, msg string) {
			gotStatus = status
			http.Error(w, msg, status)
		},
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.Host = "127.0.0.1:3425"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if gotStatus != http.StatusForbidden || rec.Code != http.StatusForbidden {
		t.Fatalf("foreign page status = %d/%d, want 403", gotStatus, rec.Code)
	}

	// Obsidian desktop app origin is permitted without a gateway key
	req2 := httptest.NewRequest(http.MethodOptions, "/v1/models", nil)
	req2.Header.Set("Origin", "app://obsidian.md")
	req2.Header.Set("Access-Control-Request-Method", "GET")
	req2.Header.Set("Access-Control-Request-Headers", "Authorization, X-Custom")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNoContent || rec2.Header().Get("Access-Control-Allow-Origin") != "app://obsidian.md" {
		t.Fatalf("Obsidian preflight = %d, header=%q", rec2.Code, rec2.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestPortBusyAndTLSHelpers(t *testing.T) {
	b, ok := WhoHolds(context.Background(), "3425",
		func(context.Context, int) (proc.Holder, bool) {
			return proc.Holder{PID: 99, Name: "tailscaled"}, true
		},
		func(context.Context, int) bool { return false },
	)
	if !ok || !b.Tailscale || b.Alt != "8443" || !strings.Contains(b.Sentence(), "Tailscale") {
		t.Fatalf("WhoHolds = %+v, %v", b, ok)
	}
	if !AddrInUse(syscall.EADDRINUSE) {
		t.Fatal("expected EADDRINUSE to match AddrInUse")
	}
	if got := Fingerprint([]byte("cert")); len(strings.Split(got, ":")) != 32 {
		t.Fatalf("Fingerprint = %q", got)
	}
	req := httptest.NewRequest(http.MethodGet, CAPath, nil)
	if !CAFileOpen(req) {
		t.Fatal("GET /magpie-ca.crt should be open")
	}
}

type closeTrackingRT struct {
	closed atomic.Int32
	fn     func(*http.Request) (*http.Response, error)
}

func (c *closeTrackingRT) RoundTrip(r *http.Request) (*http.Response, error) { return c.fn(r) }
func (c *closeTrackingRT) CloseIdleConnections()                             { c.closed.Add(1) }

func TestRegionFreshDropsIdleConnections(t *testing.T) {
	base := &closeTrackingRT{
		fn: func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"message":"User location is not supported"}}`)),
			}, nil
		},
	}
	rf := FreshAfterRegion(base, func(b []byte) bool {
		return strings.Contains(string(b), "User location is not supported")
	})
	res, err := rf.RoundTrip(httptest.NewRequest(http.MethodPost, "http://example.invalid/v1", nil))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if base.closed.Load() == 0 {
		t.Fatal("expected RegionFresh to close idle connections on regional refusal")
	}

	e := ErrClosedUnsent{Err: errors.New("eof"), Tries: 3}
	if !strings.Contains(e.Error(), ClosedUnsentWords) || !errors.Is(e, e.Err) {
		t.Fatalf("ErrClosedUnsent = %v", e)
	}
	t.Cleanup(SetUpstreamHeaderWait(50 * time.Millisecond))
	if got := UpstreamHeaderWait(); got != 50*time.Millisecond {
		t.Fatalf("UpstreamHeaderWait = %v", got)
	}
}
