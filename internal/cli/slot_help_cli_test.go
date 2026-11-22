package cli

import (
	"strings"
	"testing"
)

// An installed Agent plugin gets field syntax in help and uses it for picks.
func TestPluginAgentHelpNamesExplicitFieldForm(t *testing.T) {
	groupsHome(t)
	source := strings.Replace(goneAgentSrc, `id: "kilo", name: "Kilo"`, `id: "claude", name: "Local Agent"`, 1)
	path, _ := installKiloAgent(t, source)
	out, err := runOut(t, "claude", "--help")
	if err != nil || !strings.Contains(out, "magpie claude <field> <value>") || !strings.Contains(out, "fields: model") || strings.Contains(out, "launcher") || strings.Contains(out, " run [args") {
		t.Fatalf("claude --help for the local plugin: %v\n%s", err, out)
	}
	if err := run([]string{"claude", "model", "a/only-a"}); err != nil {
		t.Fatal(err)
	}
	if out, err := runOut(t, "claude", "model"); err != nil || !strings.Contains(out, "magpie/a/only-a") {
		t.Fatalf("claude model: %v %q", err, out)
	}
	if err := run([]string{"claude", "--model", "a/only-a"}); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("a flag: %v", err)
	}
	if err := run([]string{"claude", "model", "magpie/nope/zzz"}); err == nil || !strings.Contains(err.Error(), "isn't a model in magpie's catalog") {
		t.Errorf("unknown gateway model: %v", err)
	}
	if err := run([]string{"claude", "default"}); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, goneAgentMine)
}
