package usage

import (
	"math"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// A retired provider's historical calls can still use an explicitly stated
// price even when that provider is no longer installed or signed in.
func TestHistoricalProviderUsesExplicitOneHourCachePrice(t *testing.T) {
	pageHome(t)
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"old-provider/claude-example": {
			Input: new(4.0), Output: new(20.0), CacheRead: new(0.4), CacheWrite: new(5.0), CacheWrite1h: new(5.0),
		},
	}}); err != nil {
		t.Fatal(err)
	}
	Append(Record{Time: time.Now(), Agent: "client", Provider: "old-provider", Model: "claude-example", Input: 1, CacheWrite: 15_671, CacheWrite1h: 15_671, Status: 200})
	rows, _, _ := Ledger(All, Filter{})
	page := QueryPage(All, Filter{}, 0, 10)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 1 || !got[0].Priced || math.Abs(got[0].Cost-0.078359) > 1e-12 {
			t.Fatalf("historical call priced as %+v, want $0.078359", got)
		}
	}
}
