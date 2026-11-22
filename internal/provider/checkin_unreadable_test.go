package provider

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testCheckinerFixture(t *testing.T, now *time.Time) (checkiner, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	var mu sync.Mutex
	path := filepath.Join(t.TempDir(), "plugin-checkin.json")
	c := checkiner{
		path:  path,
		now:   func() time.Time { return *now },
		mu:    &mu,
		by:    "plugin:demo",
		label: "demo",
		accounts: func() []checkinAcct {
			return []checkinAcct{{User: "alice", On: true, key: "demo|u1", provider: "demo", do: func(context.Context) CheckinResult {
				calls.Add(1)
				return CheckinResult{Outcome: CheckinClaimed, Credit: 100, Streak: 1}
			}}}
		},
	}
	return c, &calls
}

func TestCheckinUnreadableFileLeftAlone(t *testing.T) {
	bad := map[string][]byte{
		"cut short": []byte(`{"demo|u1": {"day": "2026-10-21", "outc`),
		"zeroed":    make([]byte, 512),
		"empty":     {},
		"a list":    []byte(`[]`),
		"null":      []byte(`null`),
	}
	for name, b := range bad {
		t.Run(name, func(t *testing.T) {
			now := time.Date(2026, 10, 21, 3, 0, 0, 0, time.UTC)
			c, calls := testCheckinerFixture(t, &now)
			if err := os.WriteFile(c.path, b, 0o600); err != nil {
				t.Fatal(err)
			}
			for _, soon := range []bool{false, true} {
				rs := c.checkinNow(context.Background(), soon)
				if len(rs) != 1 || rs[0].Outcome != CheckinFailed || rs[0].Asked || rs[0].User != "alice" ||
					!strings.Contains(rs[0].Msg, c.path) {
					t.Fatalf("soon %v: %+v", soon, rs)
				}
			}
			if calls.Load() != 0 {
				t.Fatalf("asked vendor with file unread: %d calls", calls.Load())
			}
			if got, err := os.ReadFile(c.path); err != nil || !bytes.Equal(got, b) {
				t.Fatalf("the file became %q (%v), was %q", got, err, b)
			}
		})
	}

	t.Run("unreadable", func(t *testing.T) {
		var asked atomic.Int32
		path := filepath.Join(t.TempDir(), "plugin-checkin.json")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		c := checkiner{path: path, now: time.Now, mu: &pluginCheckinMu, by: "plugin:x", label: "x", recheck: true,
			accounts: func() []checkinAcct {
				return []checkinAcct{{User: "a", On: true, key: "x|a", do: func(context.Context) CheckinResult {
					asked.Add(1)
					return CheckinResult{Outcome: CheckinClaimed}
				}}}
			}}
		rs := c.checkinNow(context.Background(), true)
		if len(rs) != 1 || rs[0].Outcome != CheckinFailed || rs[0].By != "plugin:x" || asked.Load() != 0 {
			t.Fatalf("checked in %d times: %+v", asked.Load(), rs)
		}
		if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
			t.Fatalf("its place was written over: %v", err)
		}
	})
}

func TestCheckinMissingFileIsEmpty(t *testing.T) {
	now := time.Date(2026, 10, 21, 3, 0, 0, 0, time.UTC)
	c, _ := testCheckinerFixture(t, &now)
	rs := c.checkinNow(context.Background(), false)
	if len(rs) != 1 || rs[0].Outcome != CheckinClaimed || !rs[0].Asked {
		t.Fatalf("%+v", rs)
	}
}

func TestCheckinUnreadableKeepsLastGood(t *testing.T) {
	now := time.Date(2026, 10, 21, 3, 0, 0, 0, time.UTC)
	c, calls := testCheckinerFixture(t, &now)
	ctx := context.Background()
	if rs := c.checkinNow(ctx, false); len(rs) != 1 || rs[0].Outcome != CheckinClaimed {
		t.Fatalf("first: %+v", rs)
	}
	good, err := os.ReadFile(c.path)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(c.path, good[:len(good)/2], 0o600)
	if st := shownCheckins(c.path); st["demo|u1"].Outcome != CheckinClaimed {
		t.Fatalf("shown while unread: %+v", st)
	}
	if _, err := readCheckins(c.path); err == nil {
		t.Fatal("a file cut short read without an error")
	}
	os.WriteFile(c.path, good, 0o600)
	if rs := c.checkinNow(ctx, false); len(rs) != 1 || rs[0].Outcome != CheckinClaimed || rs[0].Asked {
		t.Fatalf("mended: %+v", rs)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls %d, want 1", calls.Load())
	}
}
