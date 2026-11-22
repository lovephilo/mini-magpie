package usage

import (
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

// pairAtOnce has a first build pair every chunk at once, for the tests
// of what a pairing of all of them is told apart from.
func pairAtOnce(t *testing.T) {
	span := coldSpan
	coldSpan = 0
	t.Cleanup(func() { coldSpan = span })
}

// A first start pairs the history a few weeks at a time, not at once
// (#2278), and builds the page and heatmap a pairing of every chunk does:
// a call whose gateway row is after a span's end is paired, and a span
// pairs only the chunks it reaches.
func TestFirstBuildPairsSpans(t *testing.T) {
	yesterday, _ := advanceHistory(t)
	// a call just before midnight, its gateway row just after
	at := time.Date(2026, 9, 23, 23, 59, 59, 0, time.Local)
	path := piSessionPath(at.Format("2006-01-02T15-04-05") + "_sz")
	writePiCall(t, path, "sz", "m", at, 300, 30)
	Append(Record{Time: at.Add(2 * time.Second), Agent: "pi", Provider: "openai", Model: "m", Input: 300, Output: 30, Status: 200, Session: "sz"})
	// a Pi session written over three weeks, one file: a call 20 days back
	// and one 1 day back, each through magpie too
	writeLongPiSession(t, yesterday.AddDate(0, 0, -20), yesterday.AddDate(0, 0, -1))
	// a call through magpie alone, 30 days back
	Append(Record{Time: yesterday.AddDate(0, 0, -30), Agent: "claude-code", Provider: "anthropic", Model: "c", Input: 50, Output: 5, Status: 200})
	restart := func() {
		requestCache.Lock()
		requestCache.parts, requestCache.pageOld, requestCache.heatParts, requestCache.heatOld, requestCache.heats, requestCache.pairs, requestCache.pages = nil, nil, nil, nil, nil, nil, map[pageKey]RequestPage{}
		requestCache.Unlock()
		for _, path := range []string{pageDiskPath(), heatDiskPath()} {
			os.Remove(path)
		}
	}
	restart()
	t.Cleanup(restart)
	type built struct {
		page    RequestPage
		heat    Heatmap
		written bool
	}
	build := func() built {
		var b built
		b.page = QueryPage(All, Filter{}, 0, 50)
		b.heat = HeatmapOf(Filter{})
		_, page := os.Stat(pageDiskPath())
		_, heat := os.Stat(heatDiskPath())
		b.written = page == nil && heat == nil
		return b
	}
	paired := []int{}
	pageSplitting = func(n int) { paired = append(paired, n) }
	whole := build()
	pageSplitting = nil
	if !whole.written || len(paired) == 0 {
		t.Fatal("a pairing of every chunk wrote no sums")
	}
	all := paired[0]
	for _, days := range []int{1, 4, 14} {
		coldSpan = days
		restart()
		spans := []int{}
		coldSpanning = func(n int) { spans = append(spans, n) }
		got := build()
		coldSpanning = nil
		if !got.written {
			t.Fatalf("%d days a span: no sums written", days)
		}
		if len(spans) < 2 {
			t.Fatalf("%d days a span: %d spans", days, len(spans))
		}
		pairedBelow(t, "a span", spans, 0, all)
		if !reflect.DeepEqual(got.page, whole.page) {
			t.Fatalf("%d days a span: page %+v, paired at once %+v", days, got.page, whole.page)
		}
		if !reflect.DeepEqual(got.heat, whole.heat) {
			t.Fatalf("%d days a span: heatmap %+v, paired at once %+v", days, got.heat, whole.heat)
		}
	}
	if whole.page.Total != 11 {
		t.Fatalf("page: %d rows", whole.page.Total)
	}
}

func writeLongPiSession(t *testing.T, ats ...time.Time) {
	t.Helper()
	var specs []piCallSpec
	for i, at := range ats {
		specs = append(specs, piCallSpec{
			entryID: fmt.Sprintf("long-%d", i),
			model:   "m",
			at:      at,
			input:   70 + i,
			output:  7,
		})
		Append(Record{Time: at.Add(time.Second), Agent: "pi", Provider: "openai", Model: "m", Input: 70 + i, Output: 7, Status: 200, Session: "slong"})
	}
	writePiCalls(t, piSessionPath(ats[0].Format("2006-01-02T15-04-05")+"_slong"), "slong", specs...)
}
