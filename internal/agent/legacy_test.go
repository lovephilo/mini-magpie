package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestRenameLegacy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	write := func(rel, body string) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.Save(provider.Provider{ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1", Key: "k", Models: []string{"deepseek-flash"}}); err != nil {
		t.Fatal(err)
	}
	write(".config/opencode/opencode.jsonc", `{
  // keep me
  "provider": {
    "dial": {"npm": "@ai-sdk/openai-compatible", "name": "dial", "options": {"apiKey": "dial", "baseURL": "http://127.0.0.1:3425/v1"}, "models": {}},
    "mine": {"name": "mine"}
  },
  "model": "dial/deepseek/deepseek-flash",
  "theme": "dark"
}
`)
	write(".codex/config.toml", "model_reasoning_effort = \"high\"\nmodel = \"deepseek/deepseek-flash\"\nmodel_provider = \"dial\"\nmodel_catalog_json = '"+filepath.Join(home, ".codex", "dial-models.json")+"'\n\n[projects.\"/x\"]\ntrust_level = \"trusted\"\n\n[model_providers.dial]\nname = \"dial\"\nbase_url = \"http://127.0.0.1:3425/v1\"\nwire_api = \"responses\"\nexperimental_bearer_token = \"dial\"\n")
	write(".codex/dial-models.json", "{}")
	write(".pi/agent/settings.json", `{"defaultProvider": "dial", "defaultModel": "deepseek/deepseek-flash", "theme": "dark"}`)
	write(".pi/agent/models.json", `{"providers": {"dial": {"api": "openai-completions", "apiKey": "dial", "baseUrl": "http://127.0.0.1:3425/v1", "models": []}}}`)
	write(".claude/settings.json", `{"env": {"ANTHROPIC_BASE_URL": "`+gateway.URL()+`", "ANTHROPIC_AUTH_TOKEN": "dial", "ANTHROPIC_MODEL": "deepseek/deepseek-flash"}, "theme": "dark"}`)

	retired := map[string]string{}
	for _, rel := range []string{".config/opencode/opencode.jsonc", ".codex/config.toml", ".codex/dial-models.json", ".claude/settings.json"} {
		retired[rel] = readFile(filepath.Join(home, rel))
	}
	RenameLegacy()
	for rel, want := range retired {
		fileAsMine(t, filepath.Join(home, rel), want)
	}

	piConfig := filepath.Join(home, ".pi", "agent", "settings.json")
	if v, _ := edit.GetJSON(piConfig, "defaultProvider"); v != "magpie" {
		t.Fatalf("pi provider: %q", v)
	}
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	pm := readFile(piModels)
	if strings.Contains(pm, `"dial"`) || !strings.Contains(pm, `"magpie"`) {
		t.Fatalf("pi models:\n%s", pm)
	}

	pc := readFile(piConfig)
	RenameLegacy()
	fileAsMine(t, piConfig, pc)
	fileAsMine(t, piModels, pm)
}

// RenameLegacy reads a thinking level as it is: Pi's effort field, read
// against the models Pi is offered, had the whole catalog built for it at
// every start (~52 MB with a real account's providers), though a level is
// never a dial/ model.
func TestRenameLegacyBuildsNoModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := provider.Save(provider.Provider{ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1", Key: "k", Models: []string{"deepseek-flash"}}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(home, ".pi", "agent", "settings.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"defaultProvider": "magpie", "defaultModel": "deepseek/deepseek-flash", "defaultThinkingLevel": "high"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	builtModels.Lock()
	builtModels.m = nil
	builtModels.Unlock()
	RenameLegacy()
	builtModels.Lock()
	defer builtModels.Unlock()
	for k := range builtModels.m {
		t.Errorf("RenameLegacy built %s's models", k)
	}
}
