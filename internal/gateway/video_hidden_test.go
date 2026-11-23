package gateway

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestHiddenVideomakerLeavesListsButStillFilms(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "studio", Name: "Studio", Chat: "https://studio.example/v1", Key: "key",
		Models: []string{"chat-model"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("studio", "https://studio.example/v1", []catalog.Model{
		{ID: "chat-model"},
		{ID: "video-standard", Films: true},
		{ID: "video-fast", Films: true},
		{ID: "image-model", Draws: true},
	}); err != nil {
		t.Fatal(err)
	}
	set := func(hidden []string) provider.Provider {
		t.Helper()
		found, err := provider.Find("studio")
		if err != nil {
			t.Fatal(err)
		}
		p := *found
		p.HiddenVideomakers = hidden
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
		found, _ = provider.Find("studio")
		return *found
	}
	ids := func(ms []catalog.Model) (out []string) {
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return
	}
	p := set(nil)
	if got := ids(OfferedVideomakers(p)); !slices.Equal(got, []string{"video-standard", "video-fast"}) {
		t.Fatalf("offered with none hidden %v", got)
	}

	p = set([]string{"video-standard"})
	if !slices.Equal(p.HiddenVideomakers, []string{"video-standard"}) {
		t.Fatalf("saved %v", p.HiddenVideomakers)
	}
	if got := ids(OfferedVideomakers(p)); !slices.Equal(got, []string{"video-fast"}) {
		t.Fatalf("offered %v", got)
	}
	if got := ids(Videomakers(p)); !slices.Contains(got, "video-standard") {
		t.Fatalf("videomakers lost the hidden one: %v", got)
	}
	if got := ids(OfferedDrawers(p)); !slices.Equal(got, []string{"image-model"}) {
		t.Fatalf("a hidden video model changed the image models: %v", got)
	}
	var listed []string
	for _, o := range videomakerObjects(httptest.NewRequest(http.MethodGet, "/v1/models", nil)) {
		listed = append(listed, o["id"].(string))
	}
	if !slices.Equal(listed, []string{"studio/video-fast"}) {
		t.Fatalf("video objects %v", listed)
	}
	if a := AutoVideomaker(); a != "studio/video-fast" {
		t.Fatalf("automatic %q", a)
	}
	if all, def := mediaModels(true); !slices.Equal(all, []string{"studio/video-fast"}) || def != all[0] {
		t.Fatalf("generate_video's list %v %q", all, def)
	}
	// A request can still name the hidden model.
	if q, id, ok := bareVideomaker("video-standard"); !ok || q.ID != "studio" || id != "video-standard" {
		t.Fatalf("bare hidden: %v %q %v", q.ID, id, ok)
	}
	if !filmsCustom(p, "video-standard") {
		t.Fatal("a request can no longer name the hidden video model")
	}

	p = set([]string{"video-standard", "video-fast"})
	if a := AutoVideomaker(); a != "" {
		t.Fatalf("automatic with every model hidden: %q", a)
	}
}
