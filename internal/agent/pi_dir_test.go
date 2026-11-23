package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
)

// #304: PI_CODING_AGENT_DIR moves Pi's agent folder (config.js,
// getAgentDir, "~" expanded), and a model set on Pi's row goes to
// settings.json and models.json there; ~/.pi is left alone. A relative
// one falls back to Pi's default directory.
func TestPiAgentDir(t *testing.T) {
	home := syncHome(t)
	custom := filepath.Join(home, "dotfiles", "pi")
	for _, c := range []struct{ env, want string }{
		{"", filepath.Join(home, ".pi", "agent")},
		{custom, custom},
		{"~/dotfiles/pi", custom},
		{"rel/pi", filepath.Join(home, ".pi", "agent")},
	} {
		t.Setenv("PI_CODING_AGENT_DIR", c.env)
		if a := pi(home); a.Dir != c.want || a.Path != filepath.Join(c.want, "settings.json") {
			t.Errorf("%q: %s", c.env, a.Dir)
		}
	}

	t.Setenv("PI_CODING_AGENT_DIR", custom)
	var a *Agent
	for _, x := range All() {
		if x.ID == "pi" {
			a = x
		}
	}
	if a == nil {
		t.Fatal("no pi in All()")
	}
	os.MkdirAll(custom, 0o755)
	os.WriteFile(filepath.Join(custom, "settings.json"), []byte(`{"theme": "dark", "defaultProvider": "xai", "defaultModel": "grok-4.6"}`), 0o644)
	if f := a.Field("model"); f.Get() != "xai/grok-4.6" {
		t.Fatalf("model %q", f.Get())
	}
	if err := a.Field("model").Set("magpie/relay/glm-4.6"); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(custom, "settings.json")
	for k, want := range map[string]string{"defaultProvider": "magpie", "defaultModel": "relay/glm-4.6", "theme": "dark"} {
		if v, _ := edit.GetJSON(settings, k); v != want {
			t.Fatalf("%s = %q:\n%s", k, v, readFile(settings))
		}
	}
	if v, _ := edit.GetJSON(filepath.Join(custom, "models.json"), "providers.magpie.baseUrl"); v == "" {
		t.Fatalf("models.json:\n%s", readFile(filepath.Join(custom, "models.json")))
	}
	if c := a.Check(); c != "" {
		t.Fatal(c)
	}
	if _, err := os.Stat(filepath.Join(home, ".pi")); !os.IsNotExist(err) {
		t.Fatalf("~/.pi was touched: %v", err)
	}

}
