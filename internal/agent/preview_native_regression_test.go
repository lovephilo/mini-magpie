package agent

import "testing"

func TestDisconnectPreviewKeepsDryRunForFileAgents(t *testing.T) {
	syncHome(t)
	a := mustFind(t, "pi")
	writeFile(t, a.Path, `{
  "defaultProvider": "anthropic",
  "defaultModel": "claude-sonnet-4-6"
}`)
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	before := readFile(a.Path)
	changes := previewOf(t, a)
	if !previewSays(changes, "~", `"defaultModel": "claude-sonnet-4-6"`) &&
		!previewSays(changes, "+", `"defaultModel": "claude-sonnet-4-6"`) {
		t.Fatalf("Pi preview lost the restored model: %+v", changes)
	}
	if readFile(a.Path) != before {
		t.Fatal("Pi preview wrote the live settings")
	}
}
