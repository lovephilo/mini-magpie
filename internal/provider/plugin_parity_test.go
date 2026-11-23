package provider

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/plugin"
)

func TestPluginCatalogPriceAndImages(t *testing.T) {
	type cost = plugin.Cost
	pp := plugin.Provider{ID: "fakeco", Models: []plugin.Model{
		{ID: "plan", Cost: &cost{}, Image: true, ImageSaid: true},
		{ID: "priced", Cost: &cost{Input: 1, Output: 2}, ImageSaid: true},
		{ID: "unsaid", Cost: &cost{}},
	}}
	got := map[string]catalog.Model{}
	for _, m := range pluginCatalog(pp) {
		got[m.ID] = m
	}
	if p := got["plan"].Price; p != nil {
		t.Errorf("a plan's model priced %+v", *p)
	}
	if p := got["priced"].Price; p == nil || p.Input != 1 || p.Output != 2 {
		t.Errorf("a priced model's price: %+v", p)
	}
	if in := got["plan"].ImageInput; in == nil || !*in {
		t.Errorf("a model said to take images: %v", in)
	}
	if in := got["priced"].ImageInput; in == nil || *in {
		t.Errorf("a model said to take none: %v", in)
	}
	if in := got["unsaid"].ImageInput; in != nil {
		t.Errorf("a model not said of: %v", *in)
	}
}

func TestPluginCatalogInputModalities(t *testing.T) {
	pp := plugin.Provider{ID: "fakeco", Models: []plugin.Model{
		{ID: "text-only", Inputs: []string{"text"}, InputsSaid: true},
		{ID: "said-image", Image: true, ImageSaid: true, Inputs: []string{"text", "image"}, InputsSaid: true},
		{ID: "host-default", Inputs: []string{"text"}},
	}}
	got := map[string]catalog.Model{}
	for _, m := range pluginCatalog(pp) {
		got[m.ID] = m
	}
	if in := got["text-only"].InputModalities; !slices.Equal(in, []string{"text"}) {
		t.Errorf("a model said text alone: input modalities %v, want [text]", in)
	}
	if in := got["said-image"].InputModalities; !slices.Equal(in, []string{"text", "image"}) {
		t.Errorf("a model said text and image: input modalities %v, want [text image]", in)
	}
	if in := got["host-default"].InputModalities; in != nil {
		t.Errorf("a model the host alone spoke of: input modalities %v, want none", in)
	}
}
