package stream

import (
	"crypto/tls"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestNetTraceEmptyTimingIsNil(t *testing.T) {
	var nt NetTrace
	if got := nt.Timing(time.Now(), 0); got != nil {
		t.Fatalf("empty NetTrace Timing = %+v, want nil", got)
	}
}

func TestNetTraceHooksAndTiming(t *testing.T) {
	var nt NetTrace
	var asking, asked, wrote atomic.Int64
	began := time.Now()
	ct := nt.Hooks(&asking, &asked, &wrote)

	// First request (e.g. token refresh / retry)
	ct.GetConn("vendor:443")
	ct.GotConn(httptrace.GotConnInfo{Reused: true})
	ct.WroteRequest(httptrace.WroteRequestInfo{})

	// Second request (new dial)
	time.Sleep(2 * time.Millisecond)
	ct.GetConn("vendor:443")
	ct.DNSStart(httptrace.DNSStartInfo{})
	time.Sleep(time.Millisecond)
	ct.DNSDone(httptrace.DNSDoneInfo{})
	ct.ConnectStart("tcp", "127.0.0.1:443")
	time.Sleep(time.Millisecond)
	ct.ConnectDone("tcp", "127.0.0.1:443", nil)
	ct.TLSHandshakeStart()
	time.Sleep(time.Millisecond)
	ct.TLSHandshakeDone(tls.ConnectionState{}, nil)
	ct.GotConn(httptrace.GotConnInfo{Reused: false})
	ct.WroteRequest(httptrace.WroteRequestInfo{})
	time.Sleep(2 * time.Millisecond)
	ct.GotFirstResponseByte()

	if asking.Load() == 0 || asked.Load() == 0 || wrote.Load() == 0 {
		t.Fatalf("atomic timestamps unset: asking=%d asked=%d wrote=%d", asking.Load(), asked.Load(), wrote.Load())
	}
	got := nt.Timing(began, 0)
	if got == nil {
		t.Fatal("Timing returned nil")
	}
	if got.Asks != 2 || got.Reused || got.Before <= 0 || got.Wait <= 0 || got.Head < got.Wait {
		t.Fatalf("unexpected TryNet: %+v", *got)
	}
}

func TestSentByAndTenth(t *testing.T) {
	if got := SentBy(provider.PluginForTest("p", "p")); got != "plugin" {
		t.Fatalf("SentBy(plugin) = %q, want plugin", got)
	}
	if got := SentBy(provider.Provider{ID: "a"}); got != "" {
		t.Fatalf("SentBy(keyed) = %q, want empty", got)
	}
	if got := Tenth(1234 * time.Microsecond); got != 1.2 {
		t.Fatalf("Tenth(1.234ms) = %v, want 1.2", got)
	}
}
