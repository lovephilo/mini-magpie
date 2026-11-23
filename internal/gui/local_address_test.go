package gui

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Editing and copying a stored local preset keeps its metadata. Adding
// another vendor by its preset alone is outside the add catalog.
func TestProviderAdditionKeepsSavedLocalPresets(t *testing.T) {
	sandboxHome(t)
	t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	post := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/save", strings.NewReader(body)))
		return w
	}
	if w := post(`{"id":"ollama","preset":"ollama","new":true}`); w.Code != http.StatusBadRequest {
		t.Fatalf("adding a retired preset got status %d", w.Code)
	}
	for _, c := range []struct{ id, name, chat, responses, anthropic, decide string }{
		{"ollama", "Ollama", "http://127.0.0.1:1/v1", "", "http://127.0.0.1:1", ""},
		{"omlx", "oMLX", "http://127.0.0.1:2/v1", "http://127.0.0.1:2/v1", "http://127.0.0.1:2", "http://127.0.0.1:2/v1"},
		{"lmstudio", "LM Studio", "http://127.0.0.1:3/v1", "", "", ""},
	} {
		old := provider.Provider{
			ID: c.id, Name: c.name, Preset: c.id, ListOff: true,
			Chat: c.chat, Responses: c.responses, Anthropic: c.anthropic, Decide: c.decide,
		}
		for _, endpoint := range []*string{&old.Chat, &old.Responses, &old.Anthropic, &old.Decide} {
			*endpoint = strings.Replace(*endpoint, "127.0.0.1", "localhost", 1)
		}
		if err := provider.Save(old); err != nil {
			t.Fatal(err)
		}
		def, err := provider.Find(c.id)
		if err != nil {
			t.Fatal(err)
		}
		body := `{"id":"` + c.id + `","name":"` + c.name + `","preset":"` + c.id + `","copyOf":"` + c.id + `","chat":"` + c.chat + `","responses":"` + c.responses + `","anthropic":"` + c.anthropic + `","decide":"` + c.decide + `","listOff":true,"new":true}`
		if w := post(body); w.Code != http.StatusOK {
			t.Fatalf("copying %s got status %d: %s", c.id, w.Code, w.Body)
		}
		moved, err := provider.Find(c.id + "-2")
		if err != nil {
			t.Fatal(err)
		}
		if moved.Chat != c.chat || moved.Responses != c.responses || moved.Anthropic != c.anthropic {
			t.Fatalf("%s at %q %q %q", c.id, moved.Chat, moved.Responses, moved.Anthropic)
		}
		// Only the decision address included in the form can move.
		if moved.Decide != c.decide {
			t.Fatalf("%s decides at %q, want %q", c.id, moved.Decide, c.decide)
		}
		if !moved.Ready() || moved.Key != "" {
			t.Fatalf("%s not usable with no key: ready %v", c.id, moved.Ready())
		}
		// The copy retains the saved provider's metadata.
		d, m := *def, *moved
		if m.Name != d.Name+" 2" {
			t.Fatalf("%s named %q", c.id, m.Name)
		}
		d.ID, d.Chat, d.Responses, d.Anthropic, d.Decide = "", "", "", "", ""
		m.ID, m.Chat, m.Responses, m.Anthropic, m.Decide = "", "", "", "", ""
		d.Name, m.Name = "", ""
		d.Models, m.Models = nil, nil
		if d.Preset != c.id || d.Icon != c.id || !reflect.DeepEqual(d, m) {
			t.Fatalf("%s copy metadata: original %+v\ncopy %+v", c.id, d, m)
		}
	}
}

func TestSavedPresetKeyHintUsesEndpoint(t *testing.T) {
	sandboxHome(t)
	for _, p := range []provider.Provider{
		{ID: "studio-local", Preset: "lmstudio", Chat: "http://studio.local/v1", ListOff: true},
		{ID: "studio-public", Preset: "lmstudio", Chat: "https://studio.example/v1", Key: "fixture-key", ListOff: true},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	var state providersJSON
	getJSON(t, mux, "/api/providers", &state)
	wantOptional := map[string]bool{"studio-local": true, "studio-public": false}
	for _, p := range state.Providers {
		if want, ok := wantOptional[p.ID]; ok {
			if p.Key.Optional != want {
				t.Errorf("%s: key optional = %v, want %v", p.ID, p.Key.Optional, want)
			}
			delete(wantOptional, p.ID)
		}
	}
	if len(wantOptional) != 0 {
		t.Errorf("providers missing from the editor: %v", wantOptional)
	}
	for _, p := range state.SavedPresets {
		if p.ID == "lmstudio" {
			if p.NoKey || p.KeyHint != "" {
				t.Errorf("saved preset %s advertises an optional key", p.ID)
			}
			return
		}
	}
	t.Error("saved editor metadata missing for LM Studio")
}
