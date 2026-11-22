package usage

import (
	"testing"
	"time"
)

// A page turned over the same chunks reuses the last pairing. It must give
// the page a fresh pairing gives: a gateway call its session file stands for
// is counted once, on every page and in the sums.
func TestRequestPairsReusedAcrossPages(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local))
	writePiCall(t, piSessionPath("2026-09-30T10-00-00_main-a"), "main-a", "m", now.Add(-time.Minute), 60, 6)
	writePiCall(t, piSessionPath("2026-09-30T10-00-01_solo-b"), "solo-b", "m", now.Add(-2*time.Minute), 30, 3)
	Append(Record{Time: now.Add(-time.Minute), Agent: "pi", Provider: "openai", Model: "m", Input: 60, Output: 6, Status: 200, Session: "main-a"})
	Append(Record{Time: now.Add(-3 * time.Hour), Agent: "claude", Provider: "openai", Model: "m", Input: 7, Output: 1, Status: 200})

	for _, p := range []Period{All, Today, Week} {
		want := pageFromLedger(p, Filter{}, 0, 100, LedgerOf(p, Filter{}))
		if want.Total != 3 || want.Sum.Input != 97 {
			t.Fatalf("%v: fixture pairs to %d rows, %d input", p, want.Total, want.Sum.Input)
		}
		for offset := 0; offset < 3; offset++ {
			got := QueryPage(p, Filter{}, offset, 1)
			if got.Total != 3 || got.Sum.Input != 97 || len(got.Rows) != 1 {
				t.Fatalf("%v page %d: %d rows, %d input, %d shown", p, offset, got.Total, got.Sum.Input, len(got.Rows))
			}
			if got.Rows[0].Session != want.Rows[offset].Session || got.Rows[0].Input != want.Rows[offset].Input {
				t.Fatalf("%v page %d: %+v, want %+v", p, offset, got.Rows[0].Record, want.Rows[offset].Record)
			}
		}
		equalPage(t, QueryPage(p, Filter{}, 0, 100), want)
		equalPage(t, QueryPage(p, Filter{Query: "main-a"}, 0, 100), pageFromLedger(p, Filter{Query: "main-a"}, 0, 100, LedgerOf(p, Filter{Query: "main-a"})))
	}
}
