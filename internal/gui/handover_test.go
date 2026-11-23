package gui

import (
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

func TestRestartInPlaceWaitsForRequests(t *testing.T) {
	b := gateway.Busy{Requests: 3, Last: time.Now()}
	if got := blocking(b, false); got != b {
		t.Fatalf("without a handover: %+v", got)
	}
	if got := blocking(b, true); got.Any() {
		t.Fatalf("handover waited for requests the old process can finish: %+v", got)
	}

	oldBusy, oldHands := gatewayBusy, handsOver
	t.Cleanup(func() { gatewayBusy, handsOver = oldBusy, oldHands })
	gatewayBusy = func() gateway.Busy { return gateway.Busy{Requests: 2} }
	u := &updater{state: "ready"}
	for _, hands := range []bool{false, true} {
		handsOver = func() bool { return hands }
		j := u.jsonIn("")
		if j.Handover != hands {
			t.Errorf("handover %v: the page reads %v", hands, j.Handover)
		}
		if (j.Busy != nil) == hands {
			t.Errorf("handover %v: the page shows busy %+v", hands, j.Busy)
		}
	}
}

// A restart hands over only from the app, on a Mac or Linux, with the
// gateway its own; otherwise it restarts as before.
func TestHandsOverOnlyWhereItCan(t *testing.T) {
	if handoverHost.Load() || served.Load() != nil {
		t.Skip("another test's gateway")
	}
	if handsOver() {
		t.Fatal("hands over outside the app")
	}
	oldExe := startExe
	t.Cleanup(func() { startExe = oldExe; handoverHost.Store(false) })
	startExe = "/apps/magpie"
	handoverHost.Store(true)
	if handsOver() {
		t.Fatal("hands over a gateway this magpie doesn't serve")
	}
	if beginHandover("", "/apps/magpie", false, "", false) || pending.Load() != nil {
		t.Fatal("began a handover it can't make")
	}
}
