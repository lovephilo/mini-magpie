package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// A relay can report which protocols serve each model. The user can
// choose Responses for a model that also serves Chat.
func TestCustomProviderRoutesByListedAndSelectedAPI(t *testing.T) {
	providerTestHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Write([]byte(`{"object":"list","data":[
		  {"id":"gpt-5","display_name":"Gpt 5","type_target":"openai"},
		  {"id":"deepseek-v4","type_target":"openai"},
		  {"id":"claude-sonnet-4-6","display_name":"Claude Sonnet 4.6","type_target":"anthropic"},
		  {"id":"gemini-3-flash-preview","type_target":"gemini"},
		  {"id":"new-model"}]}`))
	}))
	defer srv.Close()
	ms, _, err := catalog.FetchAt(context.Background(), srv.URL+"/v1", "k", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := Provider{ID: "relay", Key: "k", Chat: srv.URL + "/openai/v1", Responses: srv.URL + "/v1", Anthropic: srv.URL}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive(p.ID, "", ms); err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]Protocol{
		"gpt-5":                  Chat,
		"deepseek-v4":            Chat,
		"claude-sonnet-4-6":      Anthropic,
		"gemini-3-flash-preview": Chat,
		"new-model":              Chat,
	} {
		if got := p.Native(model); got != want {
			t.Errorf("%s: native %q, want %q", model, got, want)
		}
	}
	for model, never := range map[string]Protocol{"gpt-5": Anthropic, "gemini-3-flash-preview": Responses, "claude-sonnet-4-6": Chat} {
		for _, a := range p.APIs(model) {
			if a == never {
				t.Errorf("%s offered on %s", model, never)
			}
		}
	}
	if got := p.APIs("gemini-3-flash-preview"); len(got) != 1 || got[0] != Chat {
		t.Errorf("Gemini model protocols = %v, want Chat alone", got)
	}
	if err := SetModelAPI("relay/gpt-5", string(Responses)); err != nil {
		t.Fatal(err)
	}
	if got := p.Native("gpt-5"); got != Responses {
		t.Errorf("gpt-5 with an explicit API: native %q, want Responses", got)
	}
}
