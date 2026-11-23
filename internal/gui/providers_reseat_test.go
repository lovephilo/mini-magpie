package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// #200: switching a provider off moves Pi off its model, to the
// same model from a provider still on, and the page is told so.
func TestProviderOffMovesAgents(t *testing.T) {
	home := sandboxHome(t)
	testPiModel(t, home, "openai/gpt-5.4")
	for _, p := range []provider.Provider{
		{ID: "cop", Name: "Cop", Chat: "https://cop.example/v1", Key: "k", Models: []string{"gpt-5"}},
		{ID: "ds", Name: "DS", Chat: "https://ds.example/v1", Key: "k", Models: []string{"gpt-5"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	c, err := agent.Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Apply("model", "magpie/cop/gpt-5"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/off", strings.NewReader(`{"id":"cop"}`)))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var st providersJSON
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	want := agent.Move{Agent: "Pi", Field: "model", From: "cop/gpt-5", To: "ds/gpt-5"}
	if len(st.Moved) != 1 || st.Moved[0] != want {
		t.Fatalf("moved: %+v", st.Moved)
	}
	if got := c.Field("model").Get(); got != "magpie/ds/gpt-5" {
		t.Fatalf("pi: %q", got)
	}
}
