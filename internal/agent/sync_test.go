package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// syncHome is a sandbox home with a models.dev catalog that knows glm-4.6's
// window and a provider serving it.
func syncHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("HERMES_HOME", "")
	t.Setenv("MIMOCODE_HOME", "")
	t.Setenv("DEVECO_CONFIG_DIR", "")
	t.Setenv("HANA_HOME", "")
	t.Setenv("DSH_HOME", "")
	t.Setenv("DS_BOT_HOME", "")
	t.Setenv("DS_BOT_SHELL_DATA", "")
	t.Setenv("OMB_DATA_DIR", "")
	t.Setenv("AVIBE_HOME", "")
	t.Setenv("KUN_DATA_DIR", "")
	t.Setenv("NMEM_APP_CONFIG_DIR", "")
	t.Setenv("NMEM_API_URL", "")
	t.Setenv("OMO_CODING_AGENT_DIR", "")
	t.Setenv("SENPI_CODING_AGENT_DIR", "")
	t.Setenv("PRIME_AGENT_CODING_AGENT_DIR", "")
	for _, k := range []string{"MU_AGENT_DIR", "KYRN_AGENT_DIR", "MU_CODING_AGENT_DIR", "KYRN_CODING_AGENT_DIR"} {
		t.Setenv(k, "")
	}
	t.Setenv("MOTHX_DIR", "")
	t.Setenv("SHELLEY_SOCKET", "")
	t.Setenv("PENGUIN_HOME", "")
	t.Setenv("PENGUIN_PROJECT_ID", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PI_CONFIG_DIR", "")
	t.Setenv("OMP_PROFILE", "")
	t.Setenv("PI_PROFILE", "")
	noKeychain(t)
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6","limit":{"context":204800}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}}); err != nil {
		t.Fatal(err)
	}
	return home
}

// noKeychain puts a `security` that finds nothing first on PATH: the
// catalog looks for a Claude Code sign-in, on a Mac in the Keychain, which
// a test has no business reading.
func noKeychain(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	bin := t.TempDir()
	testenv.Program(t, filepath.Join(bin, "security"), "#!/bin/sh\nexit 44\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// Pi is handed each model's window: without one it takes every model for a
// 128K one.
func TestPiModelsCarryContextWindow(t *testing.T) {
	syncHome(t)
	b, _ := json.Marshal(magpieProviderJSON("pi"))
	if !strings.Contains(string(b), `"id":"relay/glm-4.6"`) || !strings.Contains(string(b), `"contextWindow":204800`) {
		t.Fatalf("%s", b)
	}
}

// Pi is handed how long a reply may be: without it Pi caps every model at
// 16384 tokens. A model whose output isn't known leaves Pi its default.
func TestPiModelsCarryMaxTokens(t *testing.T) {
	syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6","limit":{"context":204800,"output":131072}}}}}`), 0o644)
	catalog.Reset()
	b, _ := json.Marshal(magpieProviderJSON("pi"))
	if !strings.Contains(string(b), `"maxTokens":131072`) {
		t.Fatalf("%s", b)
	}

	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6","limit":{"context":204800}}}}}`), 0o644)
	catalog.Reset()
	b, _ = json.Marshal(magpieProviderJSON("pi"))
	if strings.Contains(string(b), "maxTokens") {
		t.Fatalf("unknown output sent: %s", b)
	}
}

// Catalogs keep a known output within the model context when it is given.
func TestMaxTokensWithinContextWindow(t *testing.T) {
	syncHome(t)
	check := func(limit string, want int) {
		t.Helper()
		os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6","limit":{`+limit+`}}}}}`), 0o644)
		catalog.Reset()
		pi, _ := json.Marshal(magpieProviderJSON("pi"))
		opencode, _ := json.Marshal(magpieProviderJSON("opencode"))
		n := strconv.Itoa(want)
		wants := map[string][2]string{"pi": {string(pi), `"maxTokens":` + n}}
		if strings.Contains(limit, "context") {
			wants["opencode"] = [2]string{string(opencode), `"output":` + n}
		}
		for agent, w := range wants {
			if !strings.Contains(w[0], w[1]) {
				t.Errorf("%s: want %s in %s", agent, w[1], w[0])
			}
		}
	}
	check(`"context":128000,"output":384000`, 128000)
	check(`"output":384000`, 384000)
	check(`"context":204800,"output":131072`, 131072)
	check(`"context":64000,"output":384000`, 64000)
}

// A provider added after a magpie model was picked reaches the lists agents
// keep of magpie's models; a file magpie wrote nothing into stays as it is.
func TestSyncCatalogRewritesAgentLists(t *testing.T) {
	home := syncHome(t)
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	writeFile(t, piModels, `{"providers":{"mine":{"baseUrl":"http://x"},"magpie":{"name":"magpie","models":[]}}}`)
	// connected: a block of magpie's name in an agent not on magpie is the
	// user's own (TestCatalogSyncLeavesAHandWrittenMagpieBlock)
	writeFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), `{"defaultProvider":"magpie","defaultModel":"relay/glm-4.6"}`)
	setUpInMagpie("pi")
	crushCfg := filepath.Join(home, ".config", "crush", "crush.json")
	crushBody := `{"providers":{"mine":{"base_url":"http://x"}}}`
	writeFile(t, crushCfg, crushBody)

	if err := provider.Save(provider.Provider{ID: "added", Name: "Added", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m2"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()

	pi := strings.ReplaceAll(readFile(piModels), " ", "")
	if !strings.Contains(pi, `"relay/glm-4.6"`) || !strings.Contains(pi, `"added/m2"`) ||
		!strings.Contains(pi, `"contextWindow":204800`) || !strings.Contains(pi, `"mine"`) {
		t.Errorf("pi models.json:\n%s", pi)
	}
	if got := readFile(crushCfg); got != crushBody {
		t.Errorf("crush config without magpie changed:\n%s", got)
	}

	// nothing changed since: nothing is written
	st, _ := os.Stat(piModels)
	os.Chtimes(piModels, st.ModTime().Add(-1e12), st.ModTime().Add(-1e12))
	was, _ := os.Stat(piModels)
	SyncCatalog()
	if now, _ := os.Stat(piModels); !now.ModTime().Equal(was.ModTime()) {
		t.Error("pi models.json rewritten though nothing changed")
	}
}

// magpieProviderJSON supplies the current gateway address for catalog fixtures.
func magpieProviderJSON(shape string) any {
	return magpieProviderJSONAt(shape, shape, gateway.URL())
}
