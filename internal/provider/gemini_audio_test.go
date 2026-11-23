package provider

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// geminiKindsCatalog is models.dev's rows for the models below, as
// models.dev gives them (the bundled copy, 2026-11-15): Vertex AI's Gemini
// 3.5 Flash with its audio, video and pdf, one relay that lists it with
// text and image alone, and Vertex AI's text-only GPT OSS.
const geminiKindsCatalog = `{
"google-vertex":{"id":"google-vertex","name":"Vertex","models":{
 "gemini-3.5-flash":{"id":"gemini-3.5-flash","name":"Gemini 3.5 Flash","attachment":true,"reasoning":true,"tool_call":true,"release_date":"2026-05-19","modalities":{"input":["text","image","video","audio","pdf"],"output":["text"]},"limit":{"context":1048576,"output":65536}},
 "openai/gpt-oss-120b-maas":{"id":"openai/gpt-oss-120b-maas","name":"GPT OSS 120B","attachment":false,"reasoning":true,"tool_call":true,"release_date":"2025-08-05","modalities":{"input":["text"],"output":["text"]},"limit":{"context":131072,"output":131072}}}},
"google":{"id":"google","name":"Google","models":{
 "gemini-3.5-flash":{"id":"gemini-3.5-flash","name":"Gemini 3.5 Flash","attachment":true,"reasoning":true,"tool_call":true,"release_date":"2026-05-19","modalities":{"input":["text","image","video","audio","pdf"],"output":["text"]},"limit":{"context":1048576,"output":65536}}}},
"somerelay":{"id":"somerelay","name":"Some relay","models":{
 "google/gemini-3.5-flash":{"id":"google/gemini-3.5-flash","name":"Gemini 3.5 Flash","attachment":true,"tool_call":true,"release_date":"2026-05-19","modalities":{"input":["text","image"],"output":["text"]},"limit":{"context":1048576,"output":65536}}}}
}`

func geminiKinds(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog.CachePath(), []byte(geminiKindsCatalog), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
}

// A relay's bare model entry gets its input modalities from models.dev
// when its list says nothing. A text-only model keeps its modalities,
// and an explicit list entry keeps the inputs it reports.
func TestGeminiTakesAudioWhereverServed(t *testing.T) {
	providerTestHome(t)
	geminiKinds(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Gemini: "https://relay.example/v1beta", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("relay", "https://relay.example/v1beta", []catalog.Model{
		{ID: "gemini-3.5-flash", Name: "gemini-3.5-flash"},
		{ID: "openai/gpt-oss-120b-maas"},
		{ID: "said", InputModalities: []string{"text", "image"}, ImageInput: ptrBool(true)},
	}); err != nil {
		t.Fatal(err)
	}
	p, err := Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	entry := func(model string) Entry {
		t.Helper()
		for _, m := range p.Exposed() {
			if m.ID == model {
				return entryFor(*p, m, s)
			}
		}
		t.Fatalf("relay doesn't list %s", model)
		return Entry{}
	}
	for _, c := range []struct {
		model string
		in    []string
	}{
		{"gemini-3.5-flash", []string{"text", "image", "audio", "video", "pdf"}},
		{"openai/gpt-oss-120b-maas", []string{"text"}},
		{"said", []string{"text", "image"}},
	} {
		if in, _ := entry(c.model).Modalities(); !slices.Equal(in, c.in) {
			t.Errorf("relay/%s takes %v, want %v", c.model, in, c.in)
		}
	}
	// the user's word on images still decides image, and the rest stays
	if err := SetModelImage("relay/gemini-3.5-flash", ptrBool(false)); err != nil {
		t.Fatal(err)
	}
	s = settings.Load()
	if in, _ := entry("gemini-3.5-flash").Modalities(); !slices.Equal(in, []string{"text", "audio", "video", "pdf"}) {
		t.Errorf("images turned off: %v", in)
	}
}

func ptrBool(v bool) *bool { return &v }
