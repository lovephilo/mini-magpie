package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// JFunfunfun on X: Pi set by hand onto a provider of its own named magpie
// (magpie/<model>, at magpie's gateway) read as connected in magpie, which
// then wrote its own list over that provider's models on every catalog
// change, and Disconnect took the provider out. A provider named magpie
// that magpie didn't put there is the user's: the agent isn't connected,
// nothing drifts, and neither a sync, a rename nor Disconnect touches its
// files. Connecting it in magpie takes it on.
func TestPiHandWiredMagpieProviderIsTheirs(t *testing.T) {
	syncHome(t)
	a, err := Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(a.Path)
	models := filepath.Join(dir, "models.json")
	// Pi's own layout, as a person writes it (pi.dev docs: models.json
	// providers, settings.json defaultProvider/defaultModel)
	settingsJSON := `{
  "defaultProvider": "magpie",
  "defaultModel": "relay/glm-4.6",
  "defaultThinkingLevel": "medium"
}
`
	modelsJSON := `{
  "providers": {
    "magpie": {
      "baseUrl": "` + gatewayV1() + `",
      "api": "openai-completions",
      "apiKey": "sk-a-gateway-key-of-mine",
      "models": [{ "id": "relay/glm-4.6", "name": "my GLM" }]
    }
  }
}
`
	writeFile(t, a.Path, settingsJSON)
	writeFile(t, models, modelsJSON)
	same := func(when string) {
		t.Helper()
		for p, want := range map[string]string{a.Path: settingsJSON, models: modelsJSON} {
			if b, _ := os.ReadFile(p); string(b) != want {
				t.Errorf("%s rewrote %s:\n%s", when, filepath.Base(p), b)
			}
		}
	}
	if v := a.Values()["model"]; v != "magpie/relay/glm-4.6" {
		t.Fatalf("model reads %q", v)
	}
	if a.Wired() {
		t.Fatal("a provider named magpie written by hand reads as connected")
	}
	if d := a.Drift(); d != nil {
		t.Errorf("drift on a config magpie never set: %+v", d)
	}
	// a provider saved: the catalog changed, every agent's list is synced
	if err := provider.Save(provider.Provider{ID: "relay2", Name: "Relay 2", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	same("SyncCatalog")
	if _, err := RenameProvider("relay", "relay3"); err != nil {
		t.Fatal(err)
	}
	same("RenameProvider")
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	same("Disconnect")
	if a.Wired() {
		t.Fatal("connected after Disconnect")
	}

	// connected in magpie, it is magpie's: Keep (taking the config as it
	// is) leaves it so, Disconnect gives it up
	writeFile(t, a.Path, `{}`)
	os.Remove(models)
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() {
		t.Fatalf("not connected after Connect: %v", a.Values())
	}
	a.Keep()
	if !a.Wired() {
		t.Fatal("Keep took magpie's connection away")
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if a.Wired() {
		t.Fatalf("connected after Disconnect: %v", a.Values())
	}
}

// Users who connected before this release read as connected still: an
// older magpie recorded the model it set (applied.json), or, where Keep
// took that record away, stashed what the agent was on at Connect.
func TestPiConnectedBeforeStaysConnected(t *testing.T) {
	for _, c := range []struct {
		name string
		mark func(a *Agent)
	}{
		{"applied", func(a *Agent) { record(a.ID, "model", "magpie/relay/glm-4.6") }},
		{"applied, model since gone", func(a *Agent) { record(a.ID, "model", "magpie/gone/model-x") }},
		{"kept before", func(a *Agent) { stash(map[string]string{a.ID + ".connect.was": `{"model":""}`}) }},
		{"applied, then kept", func(a *Agent) { record(a.ID, "model", "magpie/relay/glm-4.6"); a.Keep() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			syncHome(t)
			a, err := Find("pi")
			if err != nil {
				t.Fatal(err)
			}
			// as magpie wrote it: the model field's Set, with nothing recorded
			if err := a.Field("model").Set("magpie/relay/glm-4.6"); err != nil {
				t.Fatal(err)
			}
			if a.Wired() {
				t.Fatal("unrecorded reads as connected")
			}
			c.mark(a)
			if !a.Wired() {
				t.Fatalf("connected before, reads as not connected: %v", a.Values())
			}
		})
	}
}

// A hand-written Aider config remains user-owned until an explicit connect.
func TestPluginHandWiredMagpieProviderIsTheirs(t *testing.T) {
	pluggedHome(t, aiderSrc)
	a := mustFind(t, "aider")
	writeFile(t, a.Path, "model: openai/deepseek/pro\nopenai-api-base: "+gatewayV1()+"\nopenai-api-key: local-key\n")
	before := readFile(a.Path)
	if a.Wired() || a.Drift() != nil {
		t.Fatal("Aider's hand-written provider was treated as managed")
	}
	SyncCatalog()
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if readFile(a.Path) != before {
		t.Fatal("a hand-written Aider config was changed")
	}
	if err := a.Connect(); err != nil || !a.Wired() {
		t.Fatalf("Aider connect: wired=%v, err=%v", a.Wired(), err)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if a.Wired() || readFile(a.Path) != before {
		t.Fatalf("Aider config after disconnect:\n%s", readFile(a.Path))
	}
}

// setUpInMagpie marks agents as connected in magpie, as Connect leaves them
// (its connect.was stash), for a test that writes a connected agent's files
// itself.
func setUpInMagpie(ids ...string) {
	for _, id := range ids {
		stash(map[string]string{id + ".connect.was": "{}"})
	}
}
