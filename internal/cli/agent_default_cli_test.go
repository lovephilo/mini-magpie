package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const piOwnModels = `{
  "providers": {
    "desk": {
      "baseUrl": "https://relay.example.com/v1",
      "api": "openai-completions",
      "apiKey": "sk-fixture",
      "models": [{"id": "model-one", "name": "Model One"}]
    }
  }
}
`

// The agent default restores both of Pi's files as they were before wiring.
func TestAgentDefaultPutsBackTheModelBefore(t *testing.T) {
	settings, models := connectPiWithOwnModels(t)
	if err := run([]string{"pi", "default"}); err != nil {
		t.Fatal(err)
	}
	fileIs(t, settings, piOwnSettings)
	fileIs(t, models, piOwnModels)
}

// The model field's default clears the model while retaining Pi's custom endpoint.
func TestAgentModelDefaultKeepsTheEndpointBefore(t *testing.T) {
	settings, models := connectPiWithOwnModels(t)
	for _, args := range [][]string{{"pi", "model", "default"}, {"pi", "default"}, {"pi", "model", "default"}} {
		if err := run(args); err != nil {
			t.Fatalf("magpie %v: %v", args, err)
		}
		b, err := os.ReadFile(settings)
		if err != nil || strings.Contains(string(b), "defaultModel") || !strings.Contains(string(b), `"theme": "dark"`) {
			t.Fatalf("settings after %v: %s (%v)", args, b, err)
		}
		b, err = os.ReadFile(models)
		if err != nil || !strings.Contains(string(b), "https://relay.example.com/v1") || strings.Contains(string(b), `"magpie"`) {
			t.Fatalf("models after %v: %s (%v)", args, b, err)
		}
	}
}

func connectPiWithOwnModels(t *testing.T) (string, string) {
	t.Helper()
	cliHome(t)
	settings := writeHomeFile(t, filepath.Join(".pi", "agent", "settings.json"), piOwnSettings)
	models := writeHomeFile(t, filepath.Join(".pi", "agent", "models.json"), piOwnModels)
	if err := run([]string{"pi", "a/m"}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{settings: `"defaultModel": "a/m"`, models: `"magpie"`} {
		b, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(b), want) {
			t.Fatalf("Pi was not wired in %s: %s (%v)", path, b, err)
		}
	}
	return settings, models
}
