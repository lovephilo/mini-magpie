package provider

import (
	"context"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

func leaveOut(t *testing.T, keys ...string) {
	t.Helper()
	s := settings.Load()
	s.CheckinOff = keys
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
}

func TestCheckinAccountLeftOut(t *testing.T) {
	signIn(t)
	now := time.Date(2026, 10, 13, 3, 0, 0, 0, time.UTC)
	c, calls := testCheckinerFixture(t, &now)
	ctx := context.Background()

	leaveOut(t, "demo|u1")
	for _, soon := range []bool{false, true} {
		if rs := c.checkinNow(ctx, soon); len(rs) != 0 {
			t.Fatalf("left out, soon %v: %+v", soon, rs)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("left out, yet asked: %d", calls.Load())
	}

	leaveOut(t, "demo|u2")
	rs := c.checkinNow(ctx, false)
	if len(rs) != 1 || rs[0].Outcome != CheckinClaimed || !rs[0].Asked {
		t.Fatalf("back on: %+v", rs)
	}
}
