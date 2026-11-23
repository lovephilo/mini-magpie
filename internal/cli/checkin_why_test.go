package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// plugins#304: an inactive or ineligible check-in says the plugin's (or
// vendor's) reason beside its label; one without a reason reads as before.
func TestCheckinSaysWhyNoneWasOffered(t *testing.T) {
	const why = "Demo check-in: Demo offered this device no daily credits campaign right now"
	old := checkinAll
	t.Cleanup(func() { checkinAll = old })
	checkinAll = func(context.Context) []provider.CheckinResult {
		return []provider.CheckinResult{
			{User: "arno", By: "plugin:demo", Vendor: "Demo", Outcome: provider.CheckinInactive, Msg: why},
			{User: "lei", By: "plugin:other", Vendor: "Other", Outcome: provider.CheckinIneligible, Msg: "this device has checked in today"},
			{User: "ann", By: "plugin:demo", Vendor: "Demo", Outcome: provider.CheckinInactive},
			{User: "bo", By: "plugin:demo", Vendor: "Demo", Outcome: provider.CheckinInactive, Msg: why, Again: true},
		}
	}
	out, err := stdoutOf(t, func() error { return checkinPluginAccounts(false) })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Demo arno no check-in event now · " + why,
		"Other lei not eligible for the check-in · this device has checked in today",
		"Demo bo no check-in event now · " + why + " · magpie asks again later",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Demo ann") && !strings.HasSuffix(strings.TrimSpace(l), "ann no check-in event now") {
			t.Errorf("no reason, as before: %q", l)
		}
	}
}
