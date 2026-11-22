package usage

import (
	"os"
	"reflect"
	"testing"
	"time"
)

// advanceHistory writes a Pi call, each with its gateway call, 368,
// 40, 20, 10, 5, 2 and 0 days before Sunday 2026-10-04 noon, and holds
// the clock there.
func advanceHistory(t *testing.T) (yesterday, today time.Time) {
	pageHome(t)
	pairAtOnce(t)
	yesterday = holdClock(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.Local))
	for i, days := range []int{368, 40, 20, 10, 5, 2, 0} {
		id := string(rune('a' + i))
		at := yesterday.AddDate(0, 0, -days).Add(-time.Hour)
		path := piSessionPath(at.Format("2006-01-02T15-04-05") + "_s" + id)
		writePiCall(t, path, "s"+id, "m", at, 100+i, 10)
		Append(Record{Time: at.Add(time.Second), Agent: "pi", Provider: "openai", Model: "m", Input: 100 + i, Output: 10, Status: 200, Session: "s" + id})
	}
	return yesterday, yesterday.AddDate(0, 0, 1)
}

// pairedBelow fails unless every pairing since from paired fewer than all.
func pairedBelow(t *testing.T, what string, paired []int, from, all int) {
	t.Helper()
	if len(paired) == from {
		t.Fatalf("%s: nothing paired", what)
	}
	for _, n := range paired[from:] {
		if n >= all {
			t.Fatalf("%s: paired %d of %d chunks, %v", what, n, all, paired[from:])
		}
	}
}

// The first start of a day pairs only the last days' chunks for the
// heatmap: the days kept at the day before's cut stand, and the day
// between the two cuts is added (#2278). The days are a cold pairing's.
func TestHeatmapDaysAdvanceACut(t *testing.T) {
	_, today := advanceHistory(t)
	paired := []int{}
	heatPairing = func(n int) { paired = append(paired, n) }
	t.Cleanup(func() { heatPairing = nil })
	restart := func() {
		requestCache.Lock()
		requestCache.heatParts, requestCache.heatOld, requestCache.heats, requestCache.pairs, requestCache.pages = nil, nil, nil, nil, map[pageKey]RequestPage{}
		requestCache.Unlock()
	}
	restart()
	t.Cleanup(restart)
	HeatmapOf(Filter{})
	all := paired[0]
	holdClock(t, today)
	restart()
	from := len(paired)
	warm := HeatmapOf(Filter{})
	pairedBelow(t, "the next day", paired, from, all)
	if e, _ := heatDiskEntryRead(); !e.Cut.Equal(time.Date(2026, 10, 3, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("the next day's days were written at cut %v", e.Cut)
	}
	restart()
	from = len(paired)
	if again := HeatmapOf(Filter{}); !reflect.DeepEqual(again, warm) {
		t.Fatalf("started again: %+v, was %+v", again, warm)
	}
	pairedBelow(t, "started again", paired, from, all)
	restart()
	os.Remove(heatDiskPath())
	cold := HeatmapOf(Filter{})
	if !reflect.DeepEqual(warm, cold) {
		t.Fatalf("the next day %+v, cold %+v", warm, cold)
	}
	if len(cold.Days) != 6 {
		t.Fatalf("cold days %+v", cold.Days)
	}
}

// The first start of a day pairs only the last days' chunks for a page
// (#2278), and builds the page a pairing of every chunk does.
func TestPageCellsAdvanceACut(t *testing.T) {
	_, today := advanceHistory(t)
	paired := []int{}
	pageSplitting = func(n int) { paired = append(paired, n) }
	t.Cleanup(func() { pageSplitting = nil })
	restart := func() {
		requestCache.Lock()
		requestCache.parts, requestCache.pageOld, requestCache.pairs, requestCache.pages = nil, nil, nil, map[pageKey]RequestPage{}
		requestCache.Unlock()
	}
	restart()
	t.Cleanup(restart)
	QueryPage(All, Filter{}, 0, 1)
	all := paired[0]
	holdClock(t, today)
	restart()
	from := len(paired)
	warm := QueryPage(All, Filter{}, 0, 1)
	pairedBelow(t, "the next day", paired, from, all)
	restart()
	from = len(paired)
	if again := QueryPage(All, Filter{}, 0, 1); !reflect.DeepEqual(again, warm) {
		t.Fatalf("started again: %+v, was %+v", again, warm)
	}
	pairedBelow(t, "started again", paired, from, all)
	restart()
	os.Remove(pageDiskPath())
	cold := QueryPage(All, Filter{}, 0, 1)
	if !reflect.DeepEqual(warm, cold) {
		t.Fatalf("the next day %+v, cold %+v", warm, cold)
	}
	if cold.Total != 7 {
		t.Fatalf("cold page: %d rows", cold.Total)
	}
}
