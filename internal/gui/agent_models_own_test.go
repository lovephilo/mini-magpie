package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// An installed plugin can hide its own models without hiding the current
// selection or changing Pi's picker.
func TestAgentOwnModelsHidden(t *testing.T) {
	testModelAgent(t, sandboxHome(t))
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2"}}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	agentModelsAPI(mux)
	call := func(method, body string) (out struct {
		Own, OwnHidden bool
	}) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/agent-models/fixture", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s %d %s", method, w.Code, w.Body)
		}
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	fixture, err := agent.Find("fixture")
	if err != nil {
		t.Fatal(err)
	}
	values := func(a *agent.Agent, vals map[string]string) (own, magpie []string) {
		for _, f := range agentFields(a, vals) {
			if f.Key != "model" {
				continue
			}
			for _, o := range f.Options {
				if o.Ref != "" {
					magpie = append(magpie, o.Value)
				} else {
					own = append(own, o.Value)
				}
			}
		}
		return own, magpie
	}
	all := []string{"relay/m2", "own/model"}

	if got := call("GET", ""); !got.Own || got.OwnHidden {
		t.Fatalf("fixture's list: %+v, want its own models there and shown", got)
	}
	if own, magpie := values(fixture, map[string]string{}); !slices.Equal(own, all) || len(magpie) == 0 {
		t.Fatalf("before: own %v, magpie's %v", own, magpie)
	}

	if got := call("POST", `{"ownHidden":true}`); !got.OwnHidden {
		t.Fatalf("answered %+v", got)
	}
	if s := settings.Load().OwnModelsHidden; !slices.Equal(s, []string{"fixture"}) {
		t.Fatalf("saved %v", s)
	}
	if got := call("GET", ""); !got.Own || !got.OwnHidden {
		t.Fatalf("fixture's list after: %+v", got)
	}
	own, magpie := values(fixture, map[string]string{})
	if len(own) != 0 || !slices.Contains(magpie, "magpie/relay/m1") {
		t.Fatalf("hidden: own %v left, magpie's %v", own, magpie)
	}
	// the one it is set to stays, the others go
	if own, _ := values(fixture, map[string]string{"model": "own/model"}); !slices.Equal(own, []string{"own/model"}) {
		t.Fatalf("set to own/model: own %v", own)
	}
	// another agent's pickers are as they were
	if provider.OwnModelsHidden("pi") {
		t.Fatal("pi hides its own too")
	}
	// Hiding direct models leaves the gateway model's effort choices.
	if err := provider.SetModelEfforts("relay/m1", []string{"low", "high"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Apply("model", "magpie/relay/m1"); err != nil {
		t.Fatal(err)
	}
	var effort []agent.Option
	for _, f := range agentFields(fixture, fixture.Values()) {
		if f.Key == "effort" {
			effort = f.Options
		}
	}
	if len(effort) == 0 {
		t.Fatal("effort lost its levels")
	}

	if got := call("POST", `{"ownHidden":false}`); got.OwnHidden {
		t.Fatalf("answered %+v", got)
	}
	if own, _ := values(fixture, map[string]string{}); !slices.Equal(own, all) {
		t.Fatalf("shown again: own %v", own)
	}
	if s := settings.Load().OwnModelsHidden; len(s) != 0 {
		t.Fatalf("saved %v", s)
	}
}
