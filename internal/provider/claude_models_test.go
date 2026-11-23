package provider

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// A subscription adds newly listed models when every previously listed model
// was picked. Old saves infer the list from release dates.
func TestCodexPicksOfEveryModelTakeOnesListedSince(t *testing.T) {
	signIn(t)
	older := catalog.Model{ID: "gpt-fixture-older", Released: "2026-01-01"}
	picked := catalog.Model{ID: "gpt-fixture-picked", Released: "2026-02-01"}
	newer := catalog.Model{ID: "gpt-fixture-newer", Released: "2026-03-01"}
	list := func(ms ...catalog.Model) {
		t.Helper()
		if err := catalog.SaveLive("codex", CodexBase, ms); err != nil {
			t.Fatal(err)
		}
	}
	findCodex := func() Provider {
		t.Helper()
		p, err := Find("codex")
		if err != nil || p.Account == nil {
			t.Fatalf("ChatGPT account: %v", err)
		}
		return *p
	}
	wantPicks := func(ids ...string) {
		t.Helper()
		p := findCodex()
		if got := p.Picks(); !slices.Equal(got, ids) {
			t.Fatalf("editor picks = %v, want %v", got, ids)
		}
		if got := modelIDs(p.Exposed()); !slices.Equal(got, ids) {
			t.Fatalf("exposed models = %v, want %v", got, ids)
		}
	}

	writeFile(t, Path(), file{Providers: []Provider{{ID: "codex", Models: []string{picked.ID}}}})
	list(newer, picked)
	wantPicks(newer.ID, picked.ID)
	list(newer, picked, older)
	wantPicks(picked.ID)

	// A save records which already listed model was left unticked.
	list(newer, picked)
	if err := SetModels("codex", []string{newer.ID}); err != nil {
		t.Fatal(err)
	}
	wantPicks(newer.ID)

	list(picked)
	if err := SetModels("codex", []string{picked.ID}); err != nil {
		t.Fatal(err)
	}
	list(newer, picked)
	p := findCodex()
	if !slices.Equal(p.PickedFrom, []string{picked.ID}) {
		t.Fatalf("listed with the picks: %v", p.PickedFrom)
	}
	wantPicks(newer.ID, picked.ID)
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if p = findCodex(); !slices.Equal(p.PickedFrom, []string{picked.ID}) {
		t.Fatalf("listed after a save of the same picks: %v", p.PickedFrom)
	}
}
