package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Pi's model list goes in the order dragged on the Agents page (#855):
// the list says it can be ordered, an order comes back in it and stays in
// the settings, the hidden kept as they were; none puts magpie's back.
// An installed plugin's list takes an order of its own (#1052).
func TestAgentModelOrderAPI(t *testing.T) {
	home := sandboxHome(t)
	testModelAgent(t, home)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2", "m3"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetHiddenModels("pi", []string{"relay/m2"}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	agentModelsAPI(mux)
	type reply struct {
		Models  []agentModelJSON
		Ordered bool
	}
	call := func(method, agent, body string) (int, reply) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/agent-models/"+agent, strings.NewReader(body)))
		var out reply
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	ids := func(ms []agentModelJSON) (out []string) {
		for _, m := range ms {
			if strings.HasPrefix(m.ID, "relay/") {
				out = append(out, m.ID)
			}
		}
		return out
	}
	_, got := call("GET", "pi", "")
	if got.Ordered {
		t.Fatalf("pi: ordered %v", got.Ordered)
	}
	if want := []string{"relay/m1", "relay/m2", "relay/m3"}; !slices.Equal(ids(got.Models), want) {
		t.Fatalf("%v, want %v", ids(got.Models), want)
	}
	code, got := call("POST", "pi", `{"order":["relay/m3","relay/m1"]}`)
	if code != 200 || !got.Ordered {
		t.Fatalf("%d %+v", code, got)
	}
	if want := []string{"relay/m3", "relay/m1", "relay/m2"}; !slices.Equal(ids(got.Models), want) {
		t.Errorf("ordered %v, want %v", ids(got.Models), want)
	}
	if !slices.Equal(provider.ModelOrder("pi"), []string{"relay/m3", "relay/m1"}) {
		t.Errorf("saved %v", provider.ModelOrder("pi"))
	}
	if !provider.HiddenModels("pi")["relay/m2"] {
		t.Error("ordering showed the hidden m2")
	}
	if _, got = call("GET", "pi", ""); !got.Ordered || ids(got.Models)[0] != "relay/m3" {
		t.Errorf("read back %+v", got)
	}
	// a model added later goes after those ordered
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2", "m3", "m4"}}); err != nil {
		t.Fatal(err)
	}
	if _, got = call("GET", "pi", ""); !slices.Equal(ids(got.Models), []string{"relay/m3", "relay/m1", "relay/m2", "relay/m4"}) {
		t.Errorf("with a new model %v", ids(got.Models))
	}
	// hiding keeps the order
	call("POST", "pi", `{"hidden":["relay/m1"]}`)
	if !slices.Equal(provider.ModelOrder("pi"), []string{"relay/m3", "relay/m1"}) {
		t.Errorf("hiding lost the order: %v", provider.ModelOrder("pi"))
	}
	// none puts magpie's back
	if code, got = call("POST", "pi", `{"order":[]}`); code != 200 || got.Ordered || ids(got.Models)[0] != "relay/m1" {
		t.Errorf("%d %+v", code, got)
	}
	if len(provider.ModelOrder("pi")) != 0 {
		t.Errorf("still saved %v", provider.ModelOrder("pi"))
	}
	// every agent's list takes an order of its own (#1052), and Pi's
	// stays as it was
	if code, got = call("POST", "fixture", `{"order":["relay/m3"]}`); code != 200 || !got.Ordered {
		t.Fatalf("fixture: %d %+v", code, got)
	}
	if want := []string{"relay/m3", "relay/m1", "relay/m2", "relay/m4"}; !slices.Equal(ids(got.Models), want) {
		t.Errorf("fixture ordered %v, want %v", ids(got.Models), want)
	}
	if _, got = call("GET", "fixture", ""); !got.Ordered || ids(got.Models)[0] != "relay/m3" {
		t.Errorf("fixture read back %+v", got)
	}
	if len(provider.ModelOrder("pi")) != 0 {
		t.Errorf("fixture's order went to pi: %v", provider.ModelOrder("pi"))
	}
}
