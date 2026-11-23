package cli

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// magpie model compact off runs Codex's and Claude Code's conversations to
// the model's whole window, on compacts them at the working window again
// (Max on Discord found no way to it but the app's Settings); anything else
// is refused.
func TestModelCompactCmd(t *testing.T) {
	groupsHome(t)
	t.Cleanup(catalog.SetChanged(nil)) // no agent's files are rewritten here
	if err := modelCmd([]string{"compact"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "off"}); err != nil || !settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	if err := modelCmd([]string{"compact"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "on"}); err != nil || settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	if err := modelCmd([]string{"full-context", "full"}); err != nil || !settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	if err := modelCmd([]string{"compact", "maybe"}); err == nil {
		t.Fatal("took maybe")
	}
}

// magpie model compact codex 300k gives Codex a Long conversations of its
// own, which Claude Code doesn't take; every takes it away, and an agent
// that writes no compaction window is refused (molianyin4227 on Discord).
func TestModelCompactAgentCmd(t *testing.T) {
	groupsHome(t)
	t.Cleanup(catalog.SetChanged(nil))
	if err := modelCmd([]string{"compact", "codex", "300k"}); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	if s.ForAgent("codex").Compact() != 300000 || s.ForAgent("pi").Compact() == 300000 {
		t.Fatalf("codex %d, pi %d", s.ForAgent("codex").Compact(), s.ForAgent("pi").Compact())
	}
	if err := modelCmd([]string{"compact", "grok", "off"}); err == nil {
		t.Fatal("took unsupported agent grok")
	}
	if err := modelCmd([]string{"compact", "codex", "off"}); err != nil || !settings.Load().ForAgent("codex").FullContext || settings.Load().FullContext {
		t.Fatal(err, settings.Load().AgentCompacts)
	}
	if err := modelCmd([]string{"compact", "codex"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "codex", "every"}); err != nil {
		t.Fatal(err)
	}
	if _, has := settings.Load().AgentCompacts["codex"]; has {
		t.Fatal("every kept Codex's own")
	}
	if err := modelCmd([]string{"compact", "codex", "lots"}); err == nil {
		t.Fatal("took lots")
	}
	if len(settings.Load().AgentCompacts) != 0 {
		t.Fatal(settings.Load().AgentCompacts)
	}
}

// magpie model window pi a/m=500k gives pi a window of its
// own for that model (ul3140773077392 on X); a size alone is for every
// model, off takes them away, and a size that is not one is refused.
func TestModelAgentWindowCmd(t *testing.T) {
	groupsHome(t)
	t.Cleanup(catalog.SetChanged(nil))
	if err := modelCmd([]string{"window", "pi", "a/m=500k", "*=256k"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"a/m": 500000, "*": 256000}
	if got := settings.Load().AgentContexts["pi"]; len(got) != 2 || got["a/m"] != want["a/m"] || got["*"] != want["*"] {
		t.Fatalf("pi: %v", got)
	}
	if err := modelCmd([]string{"window", "pi"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"window", "pi", "lots"}); err == nil {
		t.Fatal("took lots")
	}
	if len(settings.Load().AgentContexts["pi"]) != 2 {
		t.Fatal("a refused size changed them", settings.Load().AgentContexts)
	}
	if err := modelCmd([]string{"window", "pi", "off"}); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load().AgentContexts; len(got) != 0 {
		t.Fatal(got)
	}
}
