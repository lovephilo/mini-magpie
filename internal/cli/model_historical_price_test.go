package cli

import (
	"math"
	"testing"
	"time"

	magpieusage "github.com/lovephilo/mini-magpie/internal/usage"
)

// The model-wide command must price historical calls whose provider is gone,
// including a stated one-hour cache rate.
func TestModelPriceCmdForRemovedProvider(t *testing.T) {
	groupsHome(t)
	if _, err := refusedArgs(t, "price", "*/claude-example", "4,20,0.4,5,5"); err != nil {
		t.Fatal(err)
	}
	magpieusage.Append(magpieusage.Record{Time: time.Now(), Agent: "client", Provider: "old-provider", Model: "claude-example", Input: 1, CacheWrite: 15_671, CacheWrite1h: 15_671, Status: 200})
	page := magpieusage.QueryPage(magpieusage.All, magpieusage.Filter{}, 0, 10)
	if len(page.Rows) != 1 || !page.Rows[0].Priced || math.Abs(page.Rows[0].Cost-0.078359) > 1e-12 {
		t.Fatalf("historical call priced as %+v, want $0.078359", page.Rows)
	}
}
