package agent

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestAgentRegistryWithLocalPlugin(t *testing.T) {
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

	if got := ids(All()); !slices.Equal(got, []string{"codex", "opencode", "philo", "pi"}) {
		t.Errorf("registered %v, want Pi, both bundled agents and the local plugin", got)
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

func TestBundledOpenCode(t *testing.T) {
	home := pluggedHome(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(home, ".config", "opencode")
	path := filepath.Join(dir, "opencode.json")
	find := func(want string) *Agent {
		t.Helper()
		a, err := Find("opencode-native")
		if err != nil || a.ID != "opencode" || a.Bin != "opencode-native" || a.Path != want {
			t.Fatalf("want OpenCode v2 at %s, got %+v, %v", want, a, err)
		}
		return a
	}
	if err := provider.SetModelEfforts("deepseek/pro", []string{"low", "high"}); err != nil {
		t.Fatal(err)
	}
	a := find(path)
	if err := a.Pick("model", "magpie/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"model":                             "magpie/deepseek/pro",
		"providers.magpie.package":          "aisdk:@ai-sdk/openai-compatible",
		"providers.magpie.settings.apiKey":  gateway.TokenFor("opencode"),
		"providers.magpie.settings.baseURL": gateway.URL() + "/v1",
		"providers.magpie.models.deepseek/pro.variants.1.settings.reasoningEffort": "high",
	} {
		if got, _ := edit.GetJSON(path, k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	// A newly created, higher priority file must not divert disconnect.
	mine := `{
  // my config
  "model": "other/mine",
  "providers": {"magpie": {"settings": {"timeout": 4200}, "models": {"local": {"name": "Mine"}}}}
}
`
	writeFile(t, path+"c", mine)
	if err := find(path).Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, ok := edit.GetJSON(path, "providers"); ok {
		t.Error("disconnect left a provider behind")
	}
	fileAsMine(t, path+"c", mine)
	a = find(path + "c")
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if v, _ := edit.GetJSON(a.Path, "providers.magpie.models.local.name"); v != "Mine" {
		t.Error("custom model missing while connected")
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if v, _ := edit.GetJSON(a.Path, "model"); v != "other/mine" || !strings.Contains(readFile(a.Path), "// my config") {
		t.Error("disconnect lost the user's model or comment")
	}
	t.Setenv("OPENCODE_CONFIG_DIR", home)
	find(filepath.Join(home, "opencode.json"))
	override := filepath.Join(home, "override.jsonc")
	t.Setenv("OPENCODE_CONFIG", override)
	find(override)
}

func TestBundledAgentOverride(t *testing.T) {
	pluggedHome(t, `export const agent = { id: "philo", name: "Local", config: "~/.philo/magpie.json", model: "model" }`)
	a, err := Find("philo")
	if err != nil || a.Name != "Local" || len(PluginErrors()) != 0 || !slices.Equal(ids(All()), []string{"opencode", "philo", "pi"}) {
		t.Fatalf("local override: %+v, %v, %v", a, err, PluginErrors())
	}
	spec := a.Plugin
	if err := provider.SetPluginOff(t.Context(), spec, true); err != nil {
		t.Fatal(err)
	}
	agentplug.Reload()
	a, err = Find("philo")
	if err != nil || a.Name != "Philo" || a.Field("effort") == nil {
		t.Fatalf("bundled Philo: %+v, %v", a, err)
	}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := provider.RemovePlugin(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() {
		t.Error("removing a disabled override disconnected the bundled agent")
	}
}
