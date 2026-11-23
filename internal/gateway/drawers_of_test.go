package gateway

import (
	"net/http"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The Providers page can supply its own model list for a Gemini plugin.
// The drawing model selector consults that list once.
func TestDrawersOfTheCallersList(t *testing.T) {
	t.Setenv("FAKE_GEMINI_DRAWS", "1")
	pid := besideFake(t, "gemini-drawers", http.HandlerFunc(http.NotFound))
	p, err := provider.Find(pid)
	if err != nil {
		t.Fatal(err)
	}
	const drawer = "gemini-3-pro-image-preview"
	calls := 0
	got := DrawersOf(*p, func() []catalog.Model {
		calls++
		return []catalog.Model{{ID: "gemini-3-pro"}, {ID: drawer}}
	})
	if len(got) != 1 || got[0].ID != drawer || got[0].Provider != pid {
		t.Fatalf("drawers %+v, want %s alone", got, drawer)
	}
	if calls != 1 {
		t.Fatalf("the list was read %d times", calls)
	}
}
