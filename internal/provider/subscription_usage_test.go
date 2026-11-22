package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestCodexQuotaUsesProviderWindowDuration(t *testing.T) {
	for _, tt := range []struct {
		seconds int64
		want    string
	}{{5 * 60 * 60, "5 hours"}, {7 * 24 * 60 * 60, "7 days"}, {0, "Allowance"}} {
		if got := quotaDurationName(tt.seconds); got != tt.want {
			t.Errorf("quotaDurationName(%d) = %q, want %q", tt.seconds, got, tt.want)
		}
	}

	w := codexWindow{UsedPercent: 16, LimitWindowSecs: 7 * 24 * 60 * 60}
	if got := w.window(); got.Name != "7 days" || got.Used != 16 {
		t.Fatalf("Codex window = %+v", got)
	}
}

func TestCompactQuotaNumber(t *testing.T) {
	for _, tt := range []struct {
		in   float64
		want string
	}{{7, "7"}, {7.5, "7.5"}, {7.25, "7.25"}} {
		if got := compactNumber(tt.in); got != tt.want {
			t.Errorf("compactNumber(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// A stale copy comes back at once while it refreshes, and accounts removed
// from magpie in the meantime are left out of it.
func TestSubscriptionUsageServesStale(t *testing.T) {
	signIn(t)
	rememberLogins(true)
	// The refresh is held at the vendor, so a copy that waited for it could
	// not come back: what the stale copy returns, it returns while the
	// refresh is still in flight (#1586). Held rather than timed, because a
	// loaded machine makes a wall-clock bound say nothing either way.
	held := make(chan struct{})
	reached := make(chan struct{})
	var releaseOnce, reachedOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(held) }) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reachedOnce.Do(func() { close(reached) })
		<-held
		w.Write([]byte(`{"plan_type":"pro","rate_limit":{"allowed":true,"primary_window":{"used_percent":25,"limit_window_seconds":18000,"reset_after_seconds":1800}}}`))
	}))
	oldBase := CodexBase
	CodexBase = srv.URL + "/backend-api/codex"
	t.Cleanup(func() { CodexBase = oldBase })

	c := &subscriptionUsageCache
	c.Lock()
	// all four fields the call reads: asked is part of the state this test
	// primes, not something to inherit from whatever ran before it
	c.at, c.asked, c.pending = time.Now().Add(-time.Hour), false, nil
	c.data = []SubscriptionQuota{{Provider: "claude", Name: "Claude Code"}, {Provider: "codex", Name: "Codex"}}
	c.Unlock()
	t.Cleanup(func() {
		for {
			c.Lock()
			p := c.pending
			if p == nil {
				c.data, c.at = nil, time.Time{}
				c.Unlock()
				return
			}
			c.Unlock()
			<-p
		}
	})
	// before the wait above, which the held vendor would otherwise keep
	// blocked, and before the process is left with a server nobody closes
	t.Cleanup(func() { release(); srv.Close() })

	// The deadline is only so a copy that did wait fails as a FAIL rather
	// than hanging the run: nothing here is measured against it.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got := SubscriptionUsage(ctx)
	if len(got) != 1 || got[0].Provider != "codex" {
		t.Fatalf("got %+v, want only the cached ChatGPT card while the refresh is held", got)
	}
	if !SubscriptionUsageReading() {
		t.Fatal("the copy came back with no refresh in flight")
	}
	select {
	case <-reached:
	case <-time.After(15 * time.Second):
		t.Fatal("a stale copy did not start a refresh")
	}
	// what showed the stale copy hears when the new one lands
	landed := make(chan struct{}, 1)
	OnSubscriptionUsage(func() {
		select {
		case landed <- struct{}{}:
		default:
		}
	})
	t.Cleanup(func() { OnSubscriptionUsage(nil) })
	release()
	c.Lock()
	p := c.pending
	c.at = time.Time{}
	c.Unlock()
	if p != nil {
		<-p
	}
	SubscriptionUsage(context.Background())
	select {
	case <-landed:
	case <-time.After(15 * time.Second):
		t.Fatal("not told the refresh landed")
	}
}
