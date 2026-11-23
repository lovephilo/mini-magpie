package usage

import (
	"os"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestSummaryInvalidatesLiveFreePrice(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local))
	p := provider.Provider{ID: "office", Preset: provider.RemoteMagpiePreset, Chat: "http://127.0.0.1:1/v1", Key: "x"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	Append(Record{Time: now, Agent: "codex", Provider: p.ID, Model: "m", Input: 1000000, Status: 200})
	if err := catalog.SaveLive(p.ID, p.Chat, []catalog.Model{{ID: "m", Price: &catalog.Price{Input: 2}}}); err != nil {
		t.Fatal(err)
	}
	first := Summarize(Today)
	if first.Cost != 2 {
		t.Fatalf("need paid baseline: %#v", first.Totals)
	}
	if err := catalog.SaveLive(p.ID, p.Chat, []catalog.Model{{ID: "m", Price: &catalog.Price{}}}); err != nil {
		t.Fatal(err)
	}
	direct := summarize(Today, now, Load(time.Time{}))
	if direct.Cost != 0 {
		t.Fatalf("need free direct summary: %#v", direct.Totals)
	}
	if next := Summarize(Today); next.Cost != direct.Cost {
		t.Fatalf("cached tariff stale: cached=%v direct=%v", next.Cost, direct.Cost)
	}
}

func TestSummaryInvalidatesSameStampPrice(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local))
	s := settings.Load()
	s.ModelPrices = map[string]settings.ModelPrice{"*/m": {Input: new(2.0), Output: new(8.0), CacheRead: new(0.0), CacheWrite: new(0.0)}}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	Append(Record{Time: now, Agent: "codex", Provider: "relay", Model: "m", Input: 1000000, Status: 200})
	first := Summarize(Today)
	if first.Cost != 2 {
		t.Fatalf("need paid baseline: %#v", first.Totals)
	}
	old, err := os.Stat(settings.Path())
	if err != nil {
		t.Fatal(err)
	}
	s = settings.Load()
	s.ModelPrices = map[string]settings.ModelPrice{"*/m": {Input: new(4.0), Output: new(8.0), CacheRead: new(0.0), CacheWrite: new(0.0)}}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(settings.Path(), old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	direct := summarize(Today, now, Load(time.Time{}))
	if direct.Cost != 4 {
		t.Fatalf("direct failed coarse-stamp guard: %#v", direct.Totals)
	}
	if next := Summarize(Today); next.Cost != direct.Cost {
		t.Fatalf("cached override stale: cached=%v direct=%v", next.Cost, direct.Cost)
	}
}
