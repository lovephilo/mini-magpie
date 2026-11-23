package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentplug"
)

// A skill given to an Agent plugin that declares ~/.agents/skills is also
// visible to Pi from there. Pi gets its own link when the shared one goes.
func TestSharedSkillsWrittenOnce(t *testing.T) {
	h := sandbox(t, "claude", "goose")
	setPiVersion(t, "1.4.0")
	src := filepath.Join(h, "src/skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	shared := filepath.Join(h, ".agents/skills/pdf")
	cx, cl := filepath.Join(h, ".pi/agent/skills/pdf"), filepath.Join(h, ".claude/skills/pdf")

	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"claude", "pi", "goose"}))
	if !ours(shared, "pdf") {
		t.Error("~/.agents/skills/pdf isn't the library's")
	}
	if !ours(cl, "pdf") {
		t.Error("claude hasn't it")
	}
	if _, err := os.Lstat(cx); !os.IsNotExist(err) {
		t.Error("Pi has a second link to it")
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	also := map[string][]string{}
	for _, a := range v.Agents {
		also[a.ID] = a.SkillsAlso
	}
	for id, w := range map[string]string{"pi": "goose"} {
		if !slices.Contains(also[id], w) {
			t.Errorf("%s reads %s's skills too: %v", id, w, also[id])
		}
	}
	if slices.Contains(also["claude"], "goose") {
		t.Errorf("claude reads no ~/.agents/skills: %v", also["claude"])
	}

	// When the plugin is unticked, Pi gets its own link.
	ok(t)(SkillAgents("pdf", []string{"claude", "pi"}))
	if !ours(cx, "pdf") {
		t.Error("Pi hasn't it")
	}
	if _, err := os.Lstat(shared); !os.IsNotExist(err) {
		t.Error("~/.agents/skills still has it")
	}
	// on again: Pi's own goes, not the skill
	ok(t)(SkillAgents("pdf", []string{"claude", "pi", "goose"}))
	if _, err := os.Lstat(cx); !os.IsNotExist(err) || !ours(shared, "pdf") {
		t.Error("not once in ~/.agents/skills")
	}
	if _, err := os.Stat(filepath.Join(src, "pdf/SKILL.md")); err != nil {
		t.Error("the user's folder went")
	}
}

// A skill of the user's own in ~/.agents/skills brought into the library
// stays there as it is, and the plugin with that folder has it without
// a word of its "own skill by that name".
func TestImportSkillInSharedFolder(t *testing.T) {
	h := sandbox(t, "goose")
	shared := filepath.Join(h, ".agents/skills/orca")
	skill(t, shared, "orca", "Orca")
	ok(t)(ImportSkill("orca"))
	if fi, err := os.Lstat(shared); err != nil || !fi.IsDir() {
		t.Errorf("the shared folder's skill: %v", err)
	}
	v, _ := Read(nil)
	if len(v.Skills) != 1 || !slices.Equal(v.Skills[0].Agents, []string{"goose"}) || len(v.Skills[0].Problems) != 0 {
		t.Errorf("skills: %+v", v.Skills)
	}
	ok(t)(Sync())
}

// Droid and Grok Build read a user-wide AGENTS.md in their folders
// (~/.factory, $GROK_HOME else ~/.grok): the library's instructions reach
// them there, after what the user wrote, which stays.
func TestDroidGrokInstructions(t *testing.T) {
	h := sandbox(t, "droid", "grok")
	write(t, filepath.Join(h, ".factory/settings.json"), "")
	g := filepath.Join(h, ".grok")
	t.Setenv("GROK_HOME", g)
	write(t, filepath.Join(g, "config.toml"), "")
	files := map[string]string{"droid": filepath.Join(h, ".factory/AGENTS.md"), "grok": filepath.Join(g, "AGENTS.md")}
	for id, f := range files {
		if tg := targetByID(id); tg == nil || tg.Instructions != f {
			t.Fatalf("%s: %+v", id, tg)
		}
		write(t, f, "# Mine\n")
	}
	shared := "Use tabs."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"droid", "grok"}}))
	for id, f := range files {
		if s := read(t, f); s != "# Mine\n\n"+blockBegin+"\nUse tabs.\n"+blockEnd+"\n" {
			t.Errorf("%s's AGENTS.md:\n%s", id, s)
		}
	}
}

// Grok App's independent home (Use on a custom provider) reads AGENTS.md
// and skills beside agent-home/config.toml, not Grok Build's ~/.grok.
func TestGrokAppInstructions(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, "grok-app-data")
	t.Setenv("GROK_APP_HOME", root)
	home := filepath.Join(root, "agent-home")
	write(t, filepath.Join(home, "config.toml"), "[models]\ndefault = \"deepseek\"\n")
	inst := filepath.Join(home, "AGENTS.md")
	write(t, inst, "# Mine\n")
	plugGrokApp(t, h, home)
	tg := targetByID("grok-app")
	if tg == nil || tg.Instructions != inst || tg.Skills != filepath.Join(home, "skills") || tg.MCP == nil || tg.MCP.Path != filepath.Join(home, "config.toml") {
		t.Fatalf("Grok App library places: %+v", tg)
	}
	shared := "Use tabs."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"grok-app"}}))
	if s := read(t, inst); s != "# Mine\n\n"+blockBegin+"\nUse tabs.\n"+blockEnd+"\n" {
		t.Fatalf("AGENTS.md:\n%s", s)
	}
	if cfg := read(t, filepath.Join(home, "config.toml")); !strings.Contains(cfg, `default = "deepseek"`) {
		t.Fatalf("instructions rewrote the route:\n%s", cfg)
	}
}

// Pi reads AGENTS.override.md first, then the first existing instructions
// file. A user's CLAUDE.md is edited in place instead of shadowed.
func TestPiInstructionsFirstThere(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, ".pi", "agent")
	agents := filepath.Join(dir, "AGENTS.md")
	if tg := targetByID("pi"); tg == nil || tg.Instructions != agents || tg.Override != filepath.Join(dir, "AGENTS.override.md") {
		t.Fatalf("with no file there: %+v", tg)
	}
	inst := filepath.Join(dir, "CLAUDE.md")
	write(t, inst, "# Mine\n")
	shared := "Use tabs."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"pi"}}))
	if s := read(t, inst); s != "# Mine\n\n"+blockBegin+"\nUse tabs.\n"+blockEnd+"\n" {
		t.Fatalf("Pi's CLAUDE.md:\n%s", s)
	}
	if _, err := os.Stat(agents); !os.IsNotExist(err) {
		t.Fatalf("Pi got an AGENTS.md that hides CLAUDE.md: %v", err)
	}
	write(t, agents, "")
	if tg := targetByID("pi"); tg == nil || tg.Instructions != agents {
		t.Fatalf("AGENTS.md comes before CLAUDE.md: %+v", tg)
	}
}

func plugGrokApp(t *testing.T, h, dir string) {
	t.Helper()
	config := filepath.Join(dir, "fixture.json")
	write(t, config, "{}")
	plugAgents(t, h, agentModule(t, agentplug.Desc{ID: "grok-app", Config: config, Dir: dir, Model: "model",
		Library: agentplug.Places{Instructions: filepath.Join(dir, "AGENTS.md"), Skills: filepath.Join(dir, "skills"), MCP: filepath.Join(dir, "config.toml"), MCPFormat: "grok"},
	}))
}
