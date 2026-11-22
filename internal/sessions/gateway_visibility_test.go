package sessions

import (
	"testing"
	"time"
)

func TestGatewayVisibilityDistinguishesLegacyMarkers(t *testing.T) {
	gatewayHome(t)
	at := time.Now().Add(-time.Hour)
	if err := writeHidden([]hiddenGateway{
		{Agent: "pi", ID: "new", Last: at, Deletion: "gateway/new"},
		{Agent: "source", ID: "new", Last: at, Deletion: "gateway/new"},
		{Agent: "pi", ID: "old", Last: at},
	}); err != nil {
		t.Fatal(err)
	}
	visibility := GatewayVisibilityNow()
	if _, ok := visibility.Deleted("pi", "new"); !ok {
		t.Fatal("new displayed marker missing")
	}
	if _, ok := visibility.Deleted("source", "new"); !ok {
		t.Fatal("new source marker missing")
	}
	if _, ok := visibility.Legacy("pi", "new"); ok {
		t.Fatal("new deletion treated as a legacy display marker")
	}
	if got, ok := visibility.Legacy("pi", "old"); !ok || !got.Equal(at) || !GatewayHidden()("pi", "old", at) || GatewayHidden()("pi", "old", at.Add(time.Nanosecond)) {
		t.Fatal("legacy marker did not retain its last-request boundary")
	}
}
