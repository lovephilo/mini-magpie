package gateway

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// With provider search Off, this magpie's model list no longer tells
// another magpie that it supplies search for a model whose provider lacks it.
func TestSearchProviderOffTellsRemoteMagpie(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	setHome(t, t.TempDir())
	newOwnSearchTestProvider(t)
	p := provider.Provider{ID: "relay", Chat: "http://127.0.0.1:1/v1", Models: []string{"plain-model"}}
	e := provider.Entry{Provider: &p, Model: "plain-model"}
	if got := webSearchOf(e, canSearch()); got != searchMagpie {
		t.Fatalf("automatic: %q, want %q", got, searchMagpie)
	}
	st := settings.Load()
	st.Searcher = "off"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if got := webSearchOf(e, canSearch()); got != "" {
		t.Errorf("off, no search API: %q, want none", got)
	}
}
