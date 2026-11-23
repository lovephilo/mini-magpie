package usage

import (
	"math"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Local Pi calls, gateway calls and a plugin's own usage share a ledger.
// A call seen in both Pi's file and the gateway must be counted once, at
// the gateway provider's price, while an independent local call remains.
func TestRetainedUsagePaths(t *testing.T) {
	pageHome(t)
	pairAtOnce(t)
	previousAgents := PluginAgents
	PluginAgents = func() []Known {
		return []Known{{ID: "plugin-agent", Names: []string{"plugin-agent"}, UA: []string{"plugin-client"}}}
	}
	t.Cleanup(func() { PluginAgents = previousAgents })
	now := holdClock(t, time.Now())
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1"}); err != nil {
		t.Fatal(err)
	}
	hook := pluginCall("example-plugin", "example-plugin", plugin.OwnCall{
		Kind: KindKeepalive, Model: "m", Input: 20, Output: 2, Status: 200,
	})
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/m":            {Input: new(float64(4)), Output: new(float64(20)), CacheRead: new(float64(0)), CacheWrite: new(float64(0))},
		hook.Provider + "/m": {Input: new(float64(6)), Output: new(float64(30)), CacheRead: new(float64(0)), CacheWrite: new(float64(0))},
	}}); err != nil {
		t.Fatal(err)
	}

	at := now.Add(-3 * time.Minute)
	writePiCall(t, piSessionPath("2026-09-30T10-00-00_main"), "main", "m", at.Add(time.Second), 100, 10)
	writePiCall(t, piSessionPath("2026-09-30T10-00-01_local"), "local", "m", now.Add(-4*time.Minute), 40, 4)
	Append(Record{Time: at, Agent: "pi", Session: "main", Provider: "relay", Model: "m", Input: 100, Output: 10, Millis: 1000, Status: 200})
	Append(Record{Time: now.Add(-2 * time.Minute), Agent: "plugin-client/1.0", Session: "remote", Provider: "relay", Model: "m", Input: 7, Output: 1, Status: 200})
	hook.Time = now.Add(-time.Minute)
	Append(hook)

	page := QueryPage(All, Filter{}, 0, 20)
	if page.Total != 4 || page.Sum.Calls != 4 || page.Sum.Input != 167 || page.Sum.Output != 17 {
		t.Fatalf("ledger totals = %+v, rows = %+v", page.Sum, page.Rows)
	}
	wantCost := map[string]float64{"main": 0.0006, "local": 0.000112, "remote": 0.000048, "": 0.00018}
	for _, row := range page.Rows {
		want, ok := wantCost[row.Session]
		if !ok || !row.Priced || math.Abs(row.Cost-want) > 1e-12 {
			t.Fatalf("session %q: priced %v, cost %v, want %v", row.Session, row.Priced, row.Cost, want)
		}
		delete(wantCost, row.Session)
	}
	if len(wantCost) != 0 {
		t.Fatalf("missing sessions: %v", wantCost)
	}
	gateway, direct := Summaries(All)
	if gateway.Calls != 3 || gateway.Input != 127 || direct.Calls != 1 || direct.Input != 40 {
		t.Fatalf("gateway = %+v, direct = %+v", gateway.Totals, direct.Totals)
	}
	if g, ok := GatewaySessionByID("plugin-agent", "remote", nil); !ok || g.Input != 7 {
		t.Fatalf("plugin agent's gateway session = %+v, found %v", g, ok)
	}
	if g, ok := GatewaySessionByID("pi", "main", nil); !ok || g.Input != 100 {
		t.Fatalf("Pi's gateway session = %+v, found %v", g, ok)
	}
}

func TestWindowHoldsSeparatesProvidersWithSameAccountName(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	reset := now.Add(3 * time.Hour)
	cards := []provider.SubscriptionQuota{
		{Provider: "codex", User: "user@example.com", Windows: []provider.QuotaWindow{{Name: "5 hours", Used: 50, ResetsAt: &reset, Span: 5 * time.Hour}}},
		{Provider: "example-plugin", User: "user@example.com", Windows: []provider.QuotaWindow{{Name: "5 hours", Used: 50, ResetsAt: &reset, Span: 5 * time.Hour}}},
	}
	calls := []Record{
		{Time: now.Add(-time.Hour), Provider: "codex", ProviderAccount: "user@example.com", Input: 1000, Status: 200},
		{Time: now.Add(-time.Hour), Provider: "chatgpt-api", ProviderAccount: "user@example.com", Input: 3000, Status: 200},
		{Time: now.Add(-time.Hour), Provider: "example-plugin", ProviderAccount: "user@example.com", Input: 5000, Status: 200},
	}
	got := windowHolds(cards, now, now.Add(-24*time.Hour), func(Record) *catalog.Price { return nil }, provider.Renames{}, nil, func(each func(Record)) {
		for _, call := range calls {
			each(call)
		}
	})
	for i, want := range []int64{1000, 5000} {
		h := got[i].Windows[0].Holds
		if h == nil || h.Routed.Tokens != want || h.Tokens != 2*want {
			t.Fatalf("%s window = %+v, want %d routed tokens", cards[i].Provider, h, want)
		}
	}
}
