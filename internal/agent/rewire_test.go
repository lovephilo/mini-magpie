package agent

import (
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestPortMovesNestedAgentPluginEndpoint(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	home := pluggedHome(t, kiloGoneSrc)
	setPort(t, 3591)
	a := mustFind(t, "kilo")
	path := filepath.Join(home, ".config", "kilo", "kilo.jsonc")
	writeFile(t, path, kiloMine)
	mustApply(t, a, "model", "magpie/deepseek/pro")
	const endpoint = "provider.magpie.options.baseURL"
	if got, _ := edit.GetJSON(path, endpoint); got != "http://127.0.0.1:3591/v1" {
		t.Fatalf("initial nested endpoint: %q", got)
	}
	on := OnGateway()
	if !containsAgent(on, a.ID) {
		t.Fatalf("wired plugin is missing from the port change: %+v", a.Drift())
	}
	setPort(t, 3592)
	if _, err := Rewire(on); err != nil {
		t.Fatal(err)
	}
	if got, _ := edit.GetJSON(path, endpoint); got != "http://127.0.0.1:3592/v1" {
		t.Errorf("nested endpoint after the port change: %q", got)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	fileAsMine(t, path, kiloMine)
}

func TestRewireKeepsAnotherAgentsStash(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	pluggedHome(t, aiderSrc)
	setPort(t, 3591)
	a := mustFind(t, "aider")
	mustApply(t, a, "model", "magpie/deepseek/pro")
	f := a.Field("model")
	set := f.Set
	const other = "kilo.model"
	const value = "openai/gpt-5"
	f.Set = func(v string) error {
		if err := stash(map[string]string{other: value}); err != nil {
			return err
		}
		return set(v)
	}
	setPort(t, 3592)
	if moved, err := Rewire([]*Agent{a}); err != nil || len(moved) != 1 {
		t.Fatalf("rewired %v: %v", moved, err)
	}
	if got := stashLoad()[other]; got != value {
		t.Fatalf("another agent's stash was lost during rewire: %q", got)
	}
}

// setPort is Settings' gateway port set to p, as the Settings page saves it.
func setPort(t *testing.T, p int) {
	t.Helper()
	s := settings.Load()
	s.Port = p
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
}

// A port change rewires Pi using the same snapshot as the Settings page.
func TestPortMovesPi(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	syncHome(t)
	setPort(t, 3591)
	a := mustFind(t, "pi")
	mustApply(t, a, "model", "magpie/relay/glm-4.6")
	path := filepath.Join(a.Dir, "models.json")
	const key = "providers.magpie.baseUrl"
	if got, _ := edit.GetJSON(path, key); got != "http://127.0.0.1:3591/v1" {
		t.Fatalf("Pi before port change: %q", got)
	}
	on := OnGateway()
	if !containsAgent(on, a.ID) {
		t.Fatalf("Pi is connected but missing from OnGateway: %+v", a.Drift())
	}
	setPort(t, 3592)
	moved, err := Rewire(on)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 1 || moved[0] != "Pi" {
		t.Errorf("rewired %v, want Pi", moved)
	}
	if got, _ := edit.GetJSON(path, key); got != "http://127.0.0.1:3592/v1" {
		t.Errorf("Pi after the port changed: %q", got)
	}
	if !a.Wired() || a.Drift() != nil {
		t.Errorf("Pi after rewiring: wired=%v drift=%+v", a.Wired(), a.Drift())
	}
}

func containsAgent(as []*Agent, id string) bool {
	for _, a := range as {
		if a.ID == id {
			return true
		}
	}
	return false
}

// An agent taken off magpie before the port moved is left as it is: it is
// the user's to set again, not the move's.
func TestPortLeavesAnUnwiredAgent(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	syncHome(t)
	setPort(t, 3591)
	a := mustFind(t, "pi")
	mustApply(t, a, "model", "magpie/relay/glm-4.6")
	path := filepath.Join(a.Dir, "models.json")
	const key = "providers.magpie.baseUrl"
	const own = "http://127.0.0.1:9/v1"
	if err := edit.SetJSON(path, edit.KV{Path: key, Value: own}); err != nil {
		t.Fatal(err)
	}
	on := OnGateway()
	if containsAgent(on, a.ID) {
		t.Fatal("Pi was selected for rewiring after its endpoint changed")
	}
	setPort(t, 3592)
	if _, err := Rewire(on); err != nil {
		t.Fatal(err)
	}
	if got, _ := edit.GetJSON(path, key); got != own {
		t.Errorf("port change rewrote Pi's own endpoint to %q", got)
	}
}

// Moved, an agent still puts back what it had before magpie when switched
// off: its own endpoint and token, not magpie's at the old port, which
// setting it again there would otherwise have noted as its own.
func TestPortKeepsWhatAnAgentHadBefore(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	pluggedHome(t, aiderSrc)
	setPort(t, 3591)
	a := mustFind(t, "aider")
	const ownURL = "https://relay.example/v1"
	const ownKey = "aider-fixture-value"
	writeFile(t, a.Path, "model: gpt-5\nopenai-api-base: "+ownURL+"\nopenai-api-key: "+ownKey+"\n")
	mustApply(t, a, "model", "magpie/deepseek/pro")
	const key = "openai-api-base"
	if got, _ := edit.GetYAMLTop(a.Path, key); got != "http://127.0.0.1:3591/v1" {
		t.Fatalf("Aider before port change: %q", got)
	}
	on := OnGateway()
	if !containsAgent(on, a.ID) {
		t.Fatalf("Aider is connected but missing from OnGateway: %+v", a.Drift())
	}
	setPort(t, 3592)
	moved, err := Rewire(on)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := edit.GetYAMLTop(a.Path, key); got != "http://127.0.0.1:3592/v1" {
		t.Errorf("Aider after port change: %q, rewired %v", got, moved)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	url, _ := edit.GetYAMLTop(a.Path, key)
	token, _ := edit.GetYAMLTop(a.Path, "openai-api-key")
	if url != ownURL || token != ownKey {
		t.Errorf("disconnect failed to restore the endpoint or key: URL = %q", url)
	}
}
