package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// An export applies Pi's project choices using the destination library, keeps
// the destination's own files, and reports assignments it cannot apply.
func TestProjectExportApply(t *testing.T) {
	_, a, _ := pluginProjects(t)
	pi := []string{"pi"}
	ok(t)(ProjectPlugin(a, "acme-kit", pi))
	ok(t)(ProjectSkill(a, "tdd", pi))
	const token = "private-project-token"
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://source.test/mcp", Headers: map[string]string{"Authorization": "Bearer " + token}}))
	ok(t)(ProjectServer(a, "docs", pi))
	ok(t)(ProjectPi(a, "npm:pi-demo", "on"))
	setInstr(t, a, "Run the tests.", "pi")

	// An old project can still hold these selections and portable definitions.
	ok(t)(SaveHook("", Hook{Name: "bark", Event: "session-start", Command: "say bark", Agents: []string{}}))
	ok(t)(SaveSubagent("", Subagent{Name: "checker", Description: "Reviews code", Prompt: "You review code.", Agents: []string{}}))
	ok(t)(change(func(l *Library) error {
		p := l.project(a)
		p.Skills["tdd"] = []string{"gemini", "pi"}
		p.Servers["docs"] = []string{"codex", "pi"}
		p.InstrAgents = []string{"gemini", "pi"}
		p.SkillsOff = map[string][]string{"tdd": {"claude"}}
		p.ServersOff = map[string][]string{"docs": {"claude", "codex"}}
		p.Hooks = map[string][]string{"bark": {"claude"}}
		p.Subagents = map[string][]string{"checker": {"claude"}}
		return nil
	}))
	e, err := ExportProject(a)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{"placed", "hookRecs", "agentFiles", "instrFiles", "piRecs", "made", "madeFiles", "wrote"} {
		if strings.Contains(string(b), `"`+own+`"`) {
			t.Errorf("the export carries %s: %s", own, b)
		}
	}
	if strings.Contains(string(b), token) || strings.Contains(string(b), "https://source.test/mcp") {
		t.Errorf("the export carries the source server's settings: %s", b)
	}
	if !strings.Contains(string(b), "say bark") || !strings.Contains(string(b), "You review code.") {
		t.Errorf("the hook and subagent definitions are missing: %s", b)
	}

	sandbox(t)
	ok(t)(CreateSkill("tdd", "Destination skill", nil))
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://destination.test/mcp"}))
	var back ProjectExport
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(t.TempDir(), "c")
	gitInit(t, c)
	instr := filepath.Join(c, "AGENTS.md")
	mcp := filepath.Join(c, ".pi/mcp.json")
	settings := filepath.Join(c, ".pi/settings.json")
	legacy := filepath.Join(c, ".claude/settings.local.json")
	const legacyHooks = `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "echo mine"}]}]}}`
	write(t, instr, "My project.\n")
	write(t, mcp, `{"mcpServers":{"team":{"command":"team-mcp"}}}`)
	write(t, settings, `{"packages":["npm:pi-own"]}`)
	write(t, legacy, legacyHooks)
	ok(t)(AddProject(c))
	ok(t)(change(func(l *Library) error {
		p := l.project(c)
		p.Skills = map[string][]string{"tdd": {"cursor"}}
		p.Servers = map[string][]string{"docs": {"zcode"}}
		p.InstrAgents = []string{"qwen"}
		p.Hooks = map[string][]string{"bark": {"codex"}}
		p.Subagents = map[string][]string{"checker": {"codex"}}
		p.SkillsOff = map[string][]string{"tdd": {"claude"}}
		return nil
	}))
	if err := os.RemoveAll(a); err != nil {
		t.Fatal(err)
	}

	legacyOnly := &ProjectExport{Kind: ProjectExportKind, Version: 1, Instr: "Gemini only.", InstrAgents: []string{"gemini"}}
	if out, err := ApplyProject(c, legacyOnly); err != nil || len(out.Missing) != 1 || !strings.Contains(out.Missing[0], "gemini") {
		t.Fatalf("retired-only import: %+v, %v", out, err)
	}
	if p := loadT(t).project(c); p.Instr != "" || !slices.Equal(p.InstrAgents, []string{"qwen"}) {
		t.Fatalf("retired-only import changed instructions: %+v", p)
	}

	apply := func() *ProjectApplied {
		t.Helper()
		out, err := ApplyProject(c, &back)
		if err != nil {
			t.Fatal(err)
		}
		wantMissing := map[string]string{
			"skill tdd": "gemini", "server docs": "codex", "plugin acme-kit": "not in this library",
			"subagent checker": "claude", "hook bark": "claude", "server docs off": "claude, codex",
			"skill tdd off": "claude", "instructions": "gemini",
		}
		for _, m := range out.Missing {
			what, why, _ := strings.Cut(m, ":")
			if want := wantMissing[what]; want == "" || !strings.Contains(why, want) {
				t.Errorf("unexpected import report: %q", m)
			}
			delete(wantMissing, what)
		}
		if len(wantMissing) != 0 {
			t.Errorf("unreported choices: %v", wantMissing)
		}
		for _, r := range out.Res {
			if len(r.Problems) > 0 {
				t.Errorf("problems: %+v", r.Problems)
			}
		}
		return out
	}
	if out := apply(); !slices.Equal(out.Saved, []string{"hook bark", "subagent checker"}) {
		t.Errorf("saved: %q", out.Saved)
	}
	l := loadT(t)
	if h := l.hook("bark"); h == nil || h.Command != "say bark" || len(h.Agents) != 0 {
		t.Errorf("hook: %+v", h)
	}
	if s := l.subagent("checker"); s == nil || s.Prompt != "You review code." || len(s.Agents) != 0 {
		t.Errorf("subagent: %+v", s)
	}
	p := l.project(c)
	if p == nil || !slices.Equal(p.Skills["tdd"], []string{"cursor", "pi"}) || !slices.Equal(p.Servers["docs"], []string{"pi", "zcode"}) || !slices.Equal(p.InstrAgents, []string{"pi", "qwen"}) {
		t.Fatalf("destination Pi and historical choices: %+v", p)
	}
	if !slices.Equal(p.Hooks["bark"], []string{"codex"}) || !slices.Equal(p.Subagents["checker"], []string{"codex"}) ||
		!slices.Equal(p.SkillsOff["tdd"], []string{"claude"}) || len(p.ServersOff) != 0 {
		t.Errorf("destination historical choices: %+v", p)
	}
	if got := read(t, filepath.Join(c, ".agents/skills/tdd/SKILL.md")); !strings.Contains(got, "Destination skill") {
		t.Errorf("destination skill: %q", got)
	}
	if got := read(t, instr); got != "My project.\n\n"+block("Run the tests.")+"\n" {
		t.Errorf("destination AGENTS.md: %q", got)
	}
	s := servers(t, mcp, "mcpServers")
	docs, _ := s["docs"].(map[string]any)
	if len(s) != 2 || s["team"] == nil || docs["url"] != "https://destination.test/mcp" {
		t.Errorf("destination MCP servers: %v", s)
	}
	packages, _ := jsonOf(t, settings)["packages"].([]any)
	if !slices.Equal(packages, []any{"npm:pi-own", "npm:pi-demo"}) {
		t.Errorf("destination packages: %v", packages)
	}
	if got := read(t, legacy); got != legacyHooks {
		t.Errorf("legacy project settings: %q", got)
	}
	gone(t, filepath.Join(c, ".claude/agents/checker.md"))

	before := map[string]string{instr: read(t, instr), mcp: read(t, mcp), settings: read(t, settings)}
	if out := apply(); len(out.Saved) != 0 {
		t.Errorf("saved again: %q", out.Saved)
	}
	for file, was := range before {
		if got := read(t, file); got != was {
			t.Errorf("%s changed on reapply:\n%s", file, got)
		}
	}
	if _, err := ApplyProject(c, &ProjectExport{Kind: "other"}); err == nil {
		t.Error("a file that isn't an export was applied")
	}
}
