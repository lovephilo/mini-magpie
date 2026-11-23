package agent

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestSuffixModesReachAgentFiles(t *testing.T) {
	home := syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6"},"glm-5":{"id":"glm-5","name":"GLM-5"}}}}`), 0o644)
	catalog.Reset()
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6", "glm-5"}}); err != nil {
		t.Fatal(err)
	}
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	writeFile(t, piModels, `{"providers":{"magpie":{"name":"magpie","models":[]}}}`)
	writeFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), `{"defaultProvider":"magpie","defaultModel":"relay/glm-4.6"}`)
	setUpInMagpie("pi")
	catalog.Changed = SyncCatalog
	t.Cleanup(func() { catalog.Changed = nil })
	if err := provider.SetModelName("relay/glm-4.6", "GLM 5.3"); err != nil {
		t.Fatal(err)
	}

	names := func() map[string]string {
		var p struct {
			Providers map[string]struct {
				Models []map[string]any `json:"models"`
			} `json:"providers"`
		}
		if err := json.Unmarshal([]byte(readFile(piModels)), &p); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, m := range p.Providers["magpie"].Models {
			out[m["id"].(string)], _ = m["name"].(string)
		}
		return out
	}
	for _, c := range []struct{ mode, named, own string }{
		{provider.SuffixOn, "GLM 5.3 · Relay", "GLM-5 · Relay"},
		{provider.SuffixOwn, "GLM 5.3", "GLM-5 · Relay"},
		{provider.SuffixOff, "GLM 5.3", "GLM-5"},
		{provider.SuffixOn, "GLM 5.3 · Relay", "GLM-5 · Relay"},
	} {
		if err := provider.SetSuffixMode(c.mode); err != nil {
			t.Fatal(err)
		}
		got := names()
		if got["relay/glm-4.6"] != c.named || got["relay/glm-5"] != c.own {
			t.Fatalf("%s, pi: %v", c.mode, got)
		}
	}
}

func TestAgentSuffixReachesItsFileAlone(t *testing.T) {
	home := syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-5":{"id":"glm-5","name":"GLM-5"}}}}`), 0o644)
	catalog.Reset()
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-5"}}); err != nil {
		t.Fatal(err)
	}
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	writeFile(t, piModels, `{"providers":{"magpie":{"name":"magpie","models":[]}}}`)
	writeFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), `{"defaultProvider":"magpie","defaultModel":"relay/glm-5"}`)
	setUpInMagpie("pi")
	catalog.Changed = SyncCatalog
	t.Cleanup(func() { catalog.Changed = nil })

	piName := func() string {
		var p struct {
			Providers map[string]struct {
				Models []map[string]any `json:"models"`
			} `json:"providers"`
		}
		if err := json.Unmarshal([]byte(readFile(piModels)), &p); err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Providers["magpie"].Models {
			if m["id"] == "relay/glm-5" {
				s, _ := m["name"].(string)
				return s
			}
		}
		return ""
	}
	for _, c := range []struct{ every, pi, wantPi string }{
		{provider.SuffixOff, provider.SuffixOn, "GLM-5 · Relay"},
		{provider.SuffixOn, provider.SuffixOff, "GLM-5"},
		{provider.SuffixOff, "", "GLM-5"},
	} {
		if err := provider.SetSuffixMode(c.every); err != nil {
			t.Fatal(err)
		}
		if err := provider.SetAgentSuffix("Pi", c.pi); err != nil {
			t.Fatal(err)
		}
		if got := provider.SuffixModeFor("pi"); got != cmp.Or(c.pi, c.every) {
			t.Fatalf("pi reads %q, want %q", got, cmp.Or(c.pi, c.every))
		}
		if got := piName(); got != c.wantPi {
			t.Fatalf("every %s, pi %q: pi %q, want %q", c.every, c.pi, got, c.wantPi)
		}
	}
	if err := provider.SetAgentSuffix("pi", "sometimes"); err == nil {
		t.Fatal("took sometimes")
	}
}
