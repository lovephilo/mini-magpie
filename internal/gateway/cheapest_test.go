package gateway

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// A group routed Cheapest first sends one model to the member it costs
// least on at the request's hour. Provider a, listed first, bills at
// $0.14/$0.28 outside its rate window and double that inside it; provider
// b bills at a flat $0.20/$0.40. Outside the window a goes first, inside
// it b goes first, and the trace tells each row's effective price. In
// order on the same prices keeps the list and tells no price.
func TestCheapestFirstGroupFollowsRateWindows(t *testing.T) {
	fresh(t)
	up := httptest.NewServer(http.HandlerFunc(streamed))
	t.Cleanup(up.Close)
	to, _ := url.Parse(up.URL)
	for _, p := range []provider.Provider{
		{
			ID: "prov-a", Name: "Provider A", Key: "sk-a", Chat: "https://a.example/v1", Models: []string{"m1"},
			RateWindows: []provider.RateWindow{{Start: "09:00", End: "18:00", Rate: 2}},
		},
		{ID: "prov-b", Name: "Provider B", Key: "sk-b", Chat: "https://b.example/v1", Models: []string{"m1"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	f := func(v float64) *float64 { return &v }
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"prov-a/m1": {Input: f(0.14), Output: f(0.28), CacheRead: f(0.028), CacheWrite: f(0)},
		"prov-b/m1": {Input: f(0.20), Output: f(0.40), CacheRead: f(0.05), CacheWrite: f(0)},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{
		Name: "G", Members: []string{"prov-a/m1", "prov-b/m1"}, Routing: provider.Cheapest,
	}); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = to.Scheme, to.Host
		return http.DefaultTransport.RoundTrip(r)
	})}
	ask := func(at time.Time) *Route {
		t.Helper()
		old := priceClock
		priceClock = func() time.Time { return at }
		defer func() { priceClock = old }()
		code, body := postAs(t, s, "", `{"model":"group/g","stream":true,"messages":[{"role":"user","content":"x"}]}`)
		if code != 200 {
			t.Fatalf("code %d: %s", code, body)
		}
		return s.trace.routes[len(s.trace.routes)-1]
	}
	offPeak := time.Date(2026, 10, 28, 22, 0, 0, 0, time.Local)
	peak := time.Date(2026, 10, 28, 10, 0, 0, 0, time.Local)

	night := ask(offPeak)
	if night.Order[0].Provider != "prov-a" {
		t.Fatalf("off-peak Cheapest first went to %q first, want prov-a: %+v", night.Order[0].Provider, night.Order)
	}
	if p := night.Order[0].Price; p == nil || p.Input != 0.14 || p.Output != 0.28 {
		t.Fatalf("the off-peak row doesn't tell prov-a's base price: %+v", p)
	}

	day := ask(peak)
	if day.Order[0].Provider != "prov-b" {
		t.Fatalf("inside rate window Cheapest first went to %q first, want prov-b: %+v", day.Order[0].Provider, day.Order)
	}
	var pa *Weighed
	for i := range day.Order {
		if day.Order[i].Provider == "prov-a" {
			pa = &day.Order[i]
		}
	}
	if pa == nil || pa.Price == nil || pa.Price.Input != 0.28 || pa.Price.Output != 0.56 {
		t.Fatalf("the rate-window row doesn't tell prov-a's doubled price: %+v", pa)
	}

	// In order, inside the rate window: the list, and no row tells a price
	if err := provider.SaveGroup(provider.Group{
		Name: "G", Members: []string{"prov-a/m1", "prov-b/m1"}, Routing: provider.Ordered,
	}); err != nil {
		t.Fatal(err)
	}
	inOrder := ask(peak)
	if inOrder.Order[0].Provider != "prov-a" {
		t.Fatalf("In order went to %q first: %+v", inOrder.Order[0].Provider, inOrder.Order)
	}
	for _, w := range inOrder.Order {
		if w.Price != nil {
			t.Fatalf("an In order row tells a price: %+v", w)
		}
	}
}

// Cheapest first is a group's: a provider saved with it keeps Smart, and
// a group keeps it.
func TestCheapestFirstIsAGroupsOnly(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "rl", Name: "Relay", Key: "k", Chat: "https://relay.example/v1", Models: []string{"m"}, Routing: provider.Cheapest}); err != nil {
		t.Fatal(err)
	}
	if p, err := provider.Find("rl"); err != nil || p.Routing != "" {
		t.Fatalf("a provider kept routing cheap, want Smart: %v %+v", err, p)
	}
	if err := provider.SaveGroup(provider.Group{Name: "C", Members: []string{"rl/m"}, Routing: provider.Cheapest}); err != nil {
		t.Fatal(err)
	}
	gs := provider.Groups()
	if len(gs) != 1 || gs[0].Routing != provider.Cheapest {
		t.Fatalf("the group didn't keep Cheapest first: %+v", gs)
	}
}
