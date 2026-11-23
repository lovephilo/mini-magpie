package agent

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
)

func TestAgentRegistryPiAndPlugin(t *testing.T) {
	t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
	home := pluggedHome(t, `
export const agent = {
  id: "codex", name: "Fixture Agent", aliases: ["fixture"], bin: "fixture-agent",
  dir: "~/.fixture-agent", config: "~/.fixture-agent/settings.json", model: "model", prefix: "magpie/",
  launch: { model: "--model" },
};
export function connect({ gateway }) { return { endpoint: gateway.v1 }; }
`)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), "{}\n")

	if got := ids(All()); !slices.Equal(got, []string{"codex", "pi"}) {
		t.Errorf("registered %v, want Pi and the plugin", got)
	}
	if _, err := Find("claude"); err == nil {
		t.Error("Find returned a retired built-in")
	}
	if Starter("agy") != nil {
		t.Error("Starter returned a retired built-in")
	}
	if got := Installs(); len(got) != 1 || got[0].ID != "pi" {
		t.Errorf("Installs returned %d entries, want Pi alone", len(got))
	}
	if errs := PluginErrors(); len(errs) != 0 {
		t.Errorf("PluginErrors: %v", errs)
	}

	a, err := Find("fixture")
	if err != nil {
		t.Fatal("the local plugin's alias did not resolve")
	}
	if start := Starter("fixture"); a.Plugin == "" || start == nil || start.Plugin != a.Plugin {
		t.Fatal("Find and Starter did not return the local plugin")
	}
	if err := a.Apply("model", "magpie/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	if endpoint, _ := edit.GetJSON(a.Path, "endpoint"); endpoint != gateway.URL()+"/v1" {
		t.Errorf("plugin did not write the gateway endpoint: %q", endpoint)
	}

	legacyModels := filepath.Join(a.Dir, "dial-models.json")
	writeFile(t, legacyModels, "{}\n")
	RenameLegacy()
	fileAsMine(t, legacyModels, "{}\n")

}
