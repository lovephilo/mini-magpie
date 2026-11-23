package agent

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Renaming a routing group moves the connected Pi and plugin Agent
// onto its new reference and updates Pi’s catalog.
func TestRenameGroupMovesTheAgentsOnIt(t *testing.T) {
	pluggedHome(t, aiderSrc)
	if err := provider.SaveGroup(provider.Group{ID: "smart", Name: "Smart", Members: []string{"deepseek/pro"}}); err != nil {
		t.Fatal(err)
	}
	pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
	mustApply(t, pi, "model", "magpie/group/smart")
	mustApply(t, aider, "model", "magpie/group/smart")

	moved, err := RenameGroup("smart", "clever")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []*Agent{pi, aider} {
		if !slices.Contains(moved, a.Name) {
			t.Errorf("%s missing from rename result: %v", a.Name, moved)
		}
		if got := a.Field("model").Get(); got != "magpie/group/clever" {
			t.Errorf("%s model = %q", a.Name, got)
		}
	}
	if v, _ := edit.GetYAMLTop(aider.Path, "model"); v != "openai/group/clever" {
		t.Errorf("Aider's config model = %q", v)
	}
	models := readFile(filepath.Join(pi.Dir, "models.json"))
	if strings.Contains(models, `"group/smart"`) || !strings.Contains(models, `"group/clever"`) {
		t.Errorf("Pi's catalog after rename:\n%s", models)
	}
}

// Pi moves from a found group’s auto/<model> to its new group/<id>.
func TestRenameFoundGroupMovesTheAgentsOnIt(t *testing.T) {
	syncHome(t)
	for _, id := range []string{"relay", "relay2"} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"deepseek-v4.1-flash"}}); err != nil {
			t.Fatal(err)
		}
	}
	a := mustFind(t, "pi")
	mustApply(t, a, "model", "magpie/auto/deepseek-v4.1-flash")
	moved, err := RenameGroup("auto-deepseek-v4-1-flash", "deepseek-api-agents")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(moved, "Pi") {
		t.Errorf("Pi not reported moved: %v", moved)
	}
	if v := a.Field("model").Get(); v != "magpie/group/deepseek-api-agents" {
		t.Errorf("Pi model = %q", v)
	}
}
