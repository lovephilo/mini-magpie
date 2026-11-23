package gui

import (
	"runtime"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

// The warm-up's garbage goes back to the system when it ends, not over the
// scavenger's next minutes: an idle magpie that just started read ~470 MB.
func TestWarmUpReturnsItsGarbage(t *testing.T) {
	var keep [][]byte
	warmUp(func() {
		// a read that allocates far more than it keeps
		for range 256 {
			keep = append(keep, make([]byte, 1<<20))
		}
		keep = [][]byte{keep[0]}
	})
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	if held := m.HeapIdle - m.HeapReleased; held > 32<<20 {
		t.Fatalf("after the warm-up %d MB of freed heap is still held from the system", held>>20)
	}
	if m.HeapAlloc > 128<<20 {
		t.Fatalf("after the warm-up %d MB of heap is still in use", m.HeapAlloc>>20)
	}
	runtime.KeepAlive(keep)
}

// The warm-up reads every day's and 30 days' stats in one pass over the
// session files, not one pass each (~100 MB of garbage apiece with a real
// history), and keeps both.
func TestWarmUpReadsTheStatsInOnePass(t *testing.T) {
	statsMemo.Lock()
	saved := statsMemo.m
	statsMemo.m = nil
	statsMemo.Unlock()
	old := statsAndNative
	t.Cleanup(func() {
		statsMemo.Lock()
		statsMemo.m = saved
		statsMemo.Unlock()
		statsAndNative = old
	})
	var passes [][]int
	statsAndNative = func(days []int) ([]sessions.Stats, map[string]bool) {
		passes = append(passes, days)
		return make([]sessions.Stats, len(days)), nil
	}
	warmStats(0, 30)
	if len(passes) != 1 || len(passes[0]) != 2 {
		t.Fatalf("the warm-up's stats were read in passes %v, want one for both ranges", passes)
	}
	statsMemo.Lock()
	kept := statsMemo.m[0] != nil && statsMemo.m[30] != nil
	statsMemo.Unlock()
	if !kept {
		t.Fatal("the warm-up's stats are not kept for the page")
	}
	warmStats(0, 30)
	if len(passes) != 1 {
		t.Fatalf("stats kept were read again: passes %v", passes)
	}
}
