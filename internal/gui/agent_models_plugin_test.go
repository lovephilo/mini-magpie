package gui

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A connect-only plugin uses the catalog in its own picker. Model visibility
// on the Agents page also controls which models the plugin writes to disk.
func TestConnectOnlyPluginWritesPickedModels(t *testing.T) {
	home := sandboxHome(t)
	installAgentFixture(t, `
export const agent = { id: "fixture", name: "Fixture Agent", config: "~/.fixture-agent.json" };
export function connect({ gateway, models }) {
  return { baseURL: gateway.v1, apiKey: gateway.key, models: models.map(m => m.id) };
}
`)
	cfg := filepath.Join(home, ".fixture-agent.json")
	writeAgentTestFile(t, cfg, `{"myProvider":{"name":"Mine"}}`)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2"}}); err != nil {
		t.Fatal(err)
	}
	h := Handler(nil, nil)
	call := func(path, body string, out any) {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != 200 {
			t.Fatalf("%s %d %s", path, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	row := func() agentJSON {
		t.Helper()
		var s stateJSON
		call("/api/state", "", &s)
		for _, a := range s.Agents {
			if a.ID == "fixture" {
				return a
			}
		}
		t.Fatalf("no fixture in %+v", s.Agents)
		return agentJSON{}
	}
	var state stateJSON
	call("/api/agents/connect/fixture", "{}", &state)
	r := row()
	if !r.Wired || !r.Menu || r.Models == nil || r.Models.Shown != 2 || r.Models.Listed != 2 {
		t.Fatalf("connected plugin: wired %v, menu %v, models %+v", r.Wired, r.Menu, r.Models)
	}
	var list struct {
		Models []agentModelJSON
		Count  *modelCountJSON
	}
	call("/api/agent-models/fixture", "", &list)
	if len(list.Models) != 2 {
		t.Fatalf("its list: %+v", list.Models)
	}
	call("/api/agent-models/fixture", `{"hidden":["relay/m2"]}`, &list)
	if list.Count == nil || list.Count.Shown != 1 {
		t.Fatalf("one taken out: %+v", list.Count)
	}
	if got := provider.HiddenModels("fixture"); !got["relay/m2"] || len(got) != 1 {
		t.Fatalf("settings.hiddenModels.fixture: %v", got)
	}
	if r := row(); r.Models == nil || r.Models.Shown != 1 || r.Models.Listed != 2 {
		t.Fatalf("its row after: %+v", r.Models)
	}
	agent.SyncCatalog()
	var saved struct {
		MyProvider struct{ Name string }
		Models     []string
	}
	b, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &saved); err != nil || !slices.Equal(saved.Models, []string{"relay/m1"}) || saved.MyProvider.Name != "Mine" {
		t.Fatalf("saved plugin config: %s %v", b, err)
	}
}
