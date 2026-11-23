package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// plugins#304: an inactive or ineligible check-in says the plugin's (or
// vendor's) reason after c, and its account line points to c for it; one
// without a reason reads as before.
func TestCheckinSaysWhyNoneWasOffered(t *testing.T) {
	const why = "Demo check-in: Demo offered this device no daily credits campaign right now"
	now := time.Date(2026, 10, 24, 15, 0, 0, 0, time.FixedZone("CST", 8*3600))
	day := provider.CheckinDay(now)
	r := provider.CheckinResult{User: "arno", By: "plugin:demo", Vendor: "Demo", Day: day, Outcome: provider.CheckinInactive, Msg: why}
	if w := checkinWords(r); w != "Demo arno: no check-in event now · "+why {
		t.Errorf("inactive: %q", w)
	}
	if c := checkinCell(provider.SubscriptionQuota{Checkins: true, Checkin: &r}, now); !strings.Contains(c, "no event now · c says why") {
		t.Errorf("inactive cell: %q", c)
	}
	n := provider.CheckinResult{User: "lei", By: "plugin:other", Vendor: "Other", Day: day, Outcome: provider.CheckinIneligible, Msg: "this device has checked in today"}
	if w := checkinWords(n); w != "Other lei isn't eligible for the check-in · this device has checked in today" {
		t.Errorf("ineligible: %q", w)
	}
	a := r
	a.Again = true
	if w := checkinWords(a); !strings.HasSuffix(w, "magpie asks again later · "+why) {
		t.Errorf("again: %q", w)
	}
	r.Msg = ""
	if w := checkinWords(r); w != "Demo arno: no check-in event now" {
		t.Errorf("no reason: %q", w)
	}
	if c := checkinCell(provider.SubscriptionQuota{Checkins: true, Checkin: &r}, now); strings.Contains(c, "why") {
		t.Errorf("no reason cell: %q", c)
	}
}
