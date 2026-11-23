package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// installFixtureAgent installs an agent declaration in the test's sandbox.
func installFixtureAgent(t *testing.T) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "fixture-agent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeAgentTestFile(t, filepath.Join(dir, "package.json"), `{"name":"fixture-agent","magpie":{"agent":"./agent.js"}}`)
	writeAgentTestFile(t, filepath.Join(dir, "agent.js"), `
export const agent = {
  id: "test-agent", name: "Test Agent", aliases: ["test-alias"],
  config: "~/.test-agent/settings.json", model: "model", ua: ["test-client"]
};
export function connect({ gateway }) { return { endpoint: gateway.v1 }; }
`)
	b, err := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: dir}}})
	if err != nil {
		t.Fatal(err)
	}
	writeAgentTestFile(t, filepath.Join(settings.Dir(), "plugins.json"), string(b))
	agentplug.Reload()
	t.Cleanup(agentplug.Reload)
}
