package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateListsPiAndInstalledAgentPlugins(t *testing.T) {
	home := sandboxHome(t)
	testPiModel(t, home, "openai/gpt-5.5")
	legacy := map[string]string{
		filepath.Join(home, ".codex", "config.toml"):    `model = "gpt-5.5"`,
		filepath.Join(home, ".claude", "settings.json"): `{"model":"sonnet"}`,
		filepath.Join(home, ".paseo", "settings.json"):  `{}`,
		filepath.Join(home, ".pencil", "settings.json"): `{}`,
		filepath.Join(home, ".t3", "settings.json"):     `{}`,
	}
	for path, body := range legacy {
		writeAgentTestFile(t, path, body)
	}
	h := Handler(nil, nil)
	readRows := func() []agentJSON {
		t.Helper()
		var state stateJSON
		getJSON(t, h, "/api/state", &state)
		return state.Agents
	}
	if rows := readRows(); len(rows) != 1 || rows[0].ID != "pi" || rows[0].Name != "Pi" || rows[0].Fields[0].Value != "openai/gpt-5.5" {
		t.Fatalf("state with existing configs: %+v", rows)
	}

	installAgentFixture(t, `
export const agent = { id: "claude-desktop", name: "Fixture Desktop", config: "~/.fixture-desktop.json", model: "model", prefix: "magpie/" };
export function connect({ gateway }) { return { baseURL: gateway.v1 }; }
`)
	writeAgentTestFile(t, filepath.Join(home, ".fixture-desktop.json"), `{"model":"vendor/model"}`)
	rows := readRows()
	if len(rows) != 2 || rows[0].ID != "pi" || rows[1].ID != "claude-desktop" || rows[1].Name != "Fixture Desktop" || rows[1].Fields[0].Value != "vendor/model" || rows[1].Native != nil {
		t.Fatalf("state with an installed plugin: %+v", rows)
	}
	for path, want := range legacy {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("reading state changed %s: %s %v", path, got, err)
		}
	}
}
