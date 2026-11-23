package provider

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestCheckinOneAccountNow(t *testing.T) {
	signIn(t)
	now := time.Date(2026, 11, 2, 3, 0, 0, 0, time.UTC)
	var claims atomic.Int32
	var mu sync.Mutex
	path := filepath.Join(t.TempDir(), "plugin-checkin.json")
	mk := func(only string) checkiner {
		return checkiner{
			path:  path,
			now:   func() time.Time { return now },
			mu:    &mu,
			by:    "plugin:demo",
			label: "demo",
			only:  only,
			accounts: func() []checkinAcct {
				return []checkinAcct{
					{User: "first", On: true, key: "demo|u1", provider: "demo", do: func(context.Context) CheckinResult {
						claims.Add(1)
						return CheckinResult{Outcome: CheckinClaimed, Credit: 100}
					}},
					{User: "second", On: true, key: "demo|u2", provider: "demo", do: func(context.Context) CheckinResult {
						claims.Add(1)
						return CheckinResult{Outcome: CheckinClaimed, Credit: 100}
					}},
				}
			},
		}
	}
	ctx := context.Background()
	leaveOut(t, "demo|u2")

	c := mk("demo|u2")
	rs := c.checkinNow(ctx, true)
	if len(rs) != 1 || rs[0].User != "second" || rs[0].Outcome != CheckinClaimed || !rs[0].Asked {
		t.Fatalf("pressed for the left-out account: %+v", rs)
	}
	if claims.Load() != 1 {
		t.Fatalf("claims %d, want 1", claims.Load())
	}
	if off := settings.Load().CheckinOff; !slices.Equal(off, []string{"demo|u2"}) {
		t.Fatalf("the press changed the switch: %v", off)
	}

	rs = c.checkinNow(ctx, true)
	if len(rs) != 1 || rs[0].Asked || !rs[0].Checked() || claims.Load() != 1 {
		t.Fatalf("second press: %+v (claims=%d)", rs, claims.Load())
	}

	rs = mk("").checkinNow(ctx, false)
	if len(rs) != 1 || rs[0].User != "first" || !rs[0].Asked {
		t.Fatalf("the loop after the press: %+v", rs)
	}
}

func TestCheckinAccountNowUnknown(t *testing.T) {
	signIn(t)
	if rs := CheckInAccount(context.Background(), "", "demo|nobody"); len(rs) != 0 {
		t.Fatalf("unknown account: %+v", rs)
	}
	if rs := CheckInAccount(context.Background(), "", ""); len(rs) != 0 {
		t.Fatalf("no key: %+v", rs)
	}
}
