package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func testPiModel(t *testing.T, home, ref string) string {
	t.Helper()
	path := filepath.Join(home, ".pi", "agent", "settings.json")
	pid, model, _ := strings.Cut(ref, "/")
	body, err := json.Marshal(map[string]string{"defaultProvider": pid, "defaultModel": model})
	if err != nil {
		t.Fatal(err)
	}
	writeAgentTestFile(t, path, string(body))
	return path
}

func writeAgentTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func installAgentFixture(t *testing.T, module string) {
	t.Helper()
	dir := t.TempDir()
	writeAgentTestFile(t, filepath.Join(dir, "package.json"), `{"name":"fixture-agent","magpie":{"agent":"./agent.js"}}`)
	writeAgentTestFile(t, filepath.Join(dir, "agent.js"), module)
	list, err := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: dir}}})
	if err != nil {
		t.Fatal(err)
	}
	writeAgentTestFile(t, plugin.ListPath(), string(list))
	agentplug.Reload()
	provider.Changed()
	t.Cleanup(func() {
		agentplug.Reload()
		provider.Changed()
	})
}

const modelAgentFixture = `
export const agent = { id: "fixture", name: "Fixture Agent", config: "~/.fixture-agent.json", model: "model", prefix: "magpie/", effort: true };
export function connect({ gateway, models }) {
  return { baseURL: gateway.v1, apiKey: gateway.key, models: models.map(m => m.id) };
}
export function own() {
  return [{ value: "relay/m2", direct: "Relay" }, { value: "own/model", direct: "Fixture" }];
}
`

func testModelAgent(t *testing.T, home string) string {
	t.Helper()
	installAgentFixture(t, modelAgentFixture)
	path := filepath.Join(home, ".fixture-agent.json")
	writeAgentTestFile(t, path, `{"model":"relay/m2","baseURL":"https://example.invalid/v1","apiKey":"fixture-key","userSetting":true}`)
	return path
}

// Connecting keeps the user's model when the gateway serves it, writes the
// catalog to the agent's config, and puts back the earlier settings on disconnect.
func TestAgentConnectAPI(t *testing.T) {
	for _, id := range []string{"pi", "fixture"} {
		t.Run(id, func(t *testing.T) {
			home := sandboxHome(t)
			var cfg, modelsPath string
			if id == "pi" {
				cfg = testPiModel(t, home, "relay/m2")
				modelsPath = filepath.Join(filepath.Dir(cfg), "models.json")
			} else {
				cfg = testModelAgent(t, home)
				modelsPath = cfg
			}
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2"}}); err != nil {
				t.Fatal(err)
			}
			h := Handler(nil, nil)
			call := func(method, path, body string) agentJSON {
				t.Helper()
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
				if rec.Code != http.StatusOK {
					t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
				}
				var s stateJSON
				if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
					t.Fatal(err)
				}
				for _, a := range s.Agents {
					if a.ID == id {
						return a
					}
				}
				t.Fatalf("%s missing from %s: %+v", id, path, s.Agents)
				return agentJSON{}
			}
			connect := "/api/agents/connect/" + id
			if a := call(http.MethodGet, "/api/state", ""); a.Wired {
				t.Fatal("wired before magpie set anything")
			}
			if a := call(http.MethodPost, connect, "{}"); !a.Wired || a.Fields[0].Value != "magpie/relay/m2" {
				t.Fatalf("after connect: wired %v, model %q", a.Wired, a.Fields[0].Value)
			}
			cat, err := os.ReadFile(modelsPath)
			if err != nil || !strings.Contains(string(cat), `"relay/m1"`) || !strings.Contains(string(cat), `"relay/m2"`) {
				t.Fatalf("agent's model list: %s %v", cat, err)
			}
			call(http.MethodPost, "/api/set", `{"agent":"`+id+`","field":"model","value":"magpie/relay/m1"}`)
			if a := call(http.MethodPost, connect, "{}"); a.Fields[0].Value != "magpie/relay/m1" {
				t.Fatalf("connect again moved the model to %q", a.Fields[0].Value)
			}
			if a := call(http.MethodPost, "/api/agents/disconnect/"+id, "{}"); a.Wired || a.Fields[0].Value != "relay/m2" {
				t.Fatalf("after disconnect: wired %v, model %q", a.Wired, a.Fields[0].Value)
			}
			if id == "fixture" {
				var restored struct {
					BaseURL, APIKey string
					UserSetting     bool
				}
				data, err := os.ReadFile(cfg)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(data, &restored); err != nil || restored.BaseURL != "https://example.invalid/v1" || restored.APIKey != "fixture-key" || !restored.UserSetting || strings.Contains(string(data), `"models"`) {
					t.Fatalf("plugin settings after disconnect: %s %v", data, err)
				}
			}
		})
	}
}
