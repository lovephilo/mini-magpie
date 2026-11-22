package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pluginProjects is a sandbox with the acme-kit plugin in the library,
// given to no agent user-wide, and two projects.
func pluginProjects(t *testing.T) (h, a, b string) {
	t.Helper()
	h = sandbox(t)
	src := filepath.Join(t.TempDir(), "acme")
	writePlugin(t, src)
	ok(t)(InstallPlugins(src, nil, []string{}))
	a, b = filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	for _, d := range []string{a, b} {
		gitInit(t, d)
		ok(t)(AddProject(d))
	}
	return
}

func there(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("%s: %v", path, err)
	}
}

// A plugin assignment gives one project its skills and MCP servers. On
// withdrawal, the generated entries and empty directories are removed.
func TestProjectPluginEachPartInTheProject(t *testing.T) {
	h, a, b := pluginProjects(t)
	global := filepath.Join(h, ".pi", "agent", "mcp.json")
	before := read(t, global)
	ok(t)(ProjectPlugin(a, "acme-kit", []string{"pi"}))
	there(t, filepath.Join(a, ".agents/skills/tdd/SKILL.md"))
	if s := servers(t, filepath.Join(a, ".pi/mcp.json"), "mcpServers"); s["acme-db"] == nil {
		t.Errorf("project MCP servers: %v", s)
	}
	if got := read(t, global); got != before {
		t.Errorf("Pi's user-wide MCP file changed:\n%s", got)
	}
	gone(t, filepath.Join(h, ".pi/agent/skills/tdd"))
	gone(t, filepath.Join(b, ".agents"))
	gone(t, filepath.Join(b, ".pi"))

	ex := read(t, filepath.Join(a, ".git", "info", "exclude"))
	for _, rel := range []string{".agents/skills/tdd", ".pi/mcp.json"} {
		if !strings.Contains(ex, "/"+rel+"\n") {
			t.Errorf("%s isn't in info/exclude:\n%s", rel, ex)
		}
	}
	v := View0(t)
	if len(v.Projects) != 2 || !slices.Equal(v.Projects[0].Plugins["acme-kit"], []string{"pi"}) || len(v.Projects[1].Plugins) != 0 {
		t.Errorf("the page's projects: %+v", v.Projects)
	}

	ok(t)(ProjectPlugin(a, "acme-kit", nil))
	gone(t, filepath.Join(a, ".agents"))
	gone(t, filepath.Join(a, ".pi"))
}

// Withdrawing a plugin preserves the project's own MCP entries and settings
// and the Library skills assigned to the project independently.
func TestProjectPluginWithdrawLeavesTheUsers(t *testing.T) {
	_, a, _ := pluginProjects(t)
	nativeSkill := filepath.Join(a, ".pi/skills/team/SKILL.md")
	const nativeText = "---\nname: team\ndescription: Team playbook\n---\nTeam notes.\n"
	write(t, nativeSkill, nativeText)
	mcp := filepath.Join(a, ".pi/mcp.json")
	write(t, mcp, `{
  // mine
  "mcpServers": {"mine": {"command": "team-mcp"}},
  "other": 1
}
`)
	ok(t)(ProjectSkill(a, "tdd", []string{"pi"}))
	ok(t)(ProjectPlugin(a, "acme-kit", []string{"pi"}))
	if s := servers(t, mcp, "mcpServers"); s["mine"] == nil || s["acme-db"] == nil {
		t.Fatalf("project MCP servers: %v", s)
	}
	write(t, mcp, strings.Replace(read(t, mcp), `"team-mcp"`, `"updated-mcp"`, 1))

	ok(t)(ProjectPlugin(a, "acme-kit", nil))
	there(t, filepath.Join(a, ".agents/skills/tdd/SKILL.md"))
	if got := read(t, nativeSkill); got != nativeText {
		t.Errorf("the project's native Pi skill changed: %q", got)
	}
	doc := jsonOf(t, mcp)
	s, _ := doc["mcpServers"].(map[string]any)
	mine, _ := s["mine"].(map[string]any)
	if len(s) != 1 || mine["command"] != "updated-mcp" || doc["other"] != float64(1) || !strings.Contains(read(t, mcp), "// mine") {
		t.Errorf(".pi/mcp.json after withdrawal:\n%s", read(t, mcp))
	}
	p := loadT(t).project(a)
	if p == nil || len(p.Plugins) != 0 || len(p.Wrote[".pi/mcp.json"]) != 0 {
		t.Errorf("records left: %+v", p)
	}
}

// A plugin turned off gives a project nothing while it is off, and one
// removed from the library leaves every project it was in.
func TestProjectPluginFollowsTheLibrary(t *testing.T) {
	_, a, _ := pluginProjects(t)
	ok(t)(ProjectPlugin(a, "acme-kit", []string{"pi"}))
	there(t, filepath.Join(a, ".agents/skills/tdd/SKILL.md"))
	there(t, filepath.Join(a, ".pi/mcp.json"))
	ok(t)(PluginOn("acme-kit", false))
	gone(t, filepath.Join(a, ".agents"))
	gone(t, filepath.Join(a, ".pi"))
	ok(t)(PluginOn("acme-kit", true))
	there(t, filepath.Join(a, ".agents/skills/tdd/SKILL.md"))
	there(t, filepath.Join(a, ".pi/mcp.json"))
	ok(t)(RemovePlugin("acme-kit"))
	gone(t, filepath.Join(a, ".agents"))
	gone(t, filepath.Join(a, ".pi"))
	if p := loadT(t).project(a); p == nil || len(p.Plugins) > 0 {
		t.Errorf("the project still has it: %+v", p)
	}
}

func TestProjectPluginRetiredParts(t *testing.T) {
	_, dir, _ := pluginProjects(t)
	src := t.TempDir()
	write(t, filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"legacy-kit"}`)
	write(t, filepath.Join(src, "hooks/hooks.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo done"}]}]}}`)
	write(t, filepath.Join(src, "agents/reviewer.md"), "---\nname: reviewer\ndescription: Reviews a diff\n---\nYou review code.\n")
	ok(t)(InstallPlugins(src, nil, []string{}))
	if _, err := ProjectPlugin(dir, "legacy-kit", []string{"pi"}); err == nil || !strings.Contains(err.Error(), "hooks or subagents") {
		t.Errorf("assigning the retired-only bundle: %v", err)
	}
	if ids := loadT(t).project(dir).Plugins["legacy-kit"]; len(ids) != 0 {
		t.Errorf("retired-only bundle was assigned: %v", ids)
	}

	ok(t)(change(func(l *Library) error {
		l.project(dir).Plugins = map[string][]string{"legacy-kit": {"claude"}, "acme-kit": {"codex"}}
		return nil
	}))
	out, err := ApplyProject(dir, &ProjectExport{Kind: ProjectExportKind, Version: 1, Plugins: map[string][]string{
		"acme-kit": {"gemini", "pi"}, "legacy-kit": {"pi"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Missing) != 2 || !strings.Contains(out.Missing[0], "gemini") || !strings.Contains(out.Missing[1], "hooks or subagents") {
		t.Errorf("import report: %q", out.Missing)
	}
	p := loadT(t).project(dir)
	if !slices.Equal(p.Plugins["legacy-kit"], []string{"claude"}) || !slices.Equal(p.Plugins["acme-kit"], []string{"codex", "pi"}) {
		t.Errorf("project plugins after import: %v", p.Plugins)
	}
	there(t, filepath.Join(dir, ".agents/skills/tdd/SKILL.md"))
	ok(t)(ProjectPlugin(dir, "legacy-kit", nil))
	if _, had := loadT(t).project(dir).Plugins["legacy-kit"]; had {
		t.Error("historical assignment was not removed")
	}

	write(t, filepath.Join(src, "package.json"), `{"name":"legacy-kit","pi":{"prompts":["./review.md"]}}`)
	write(t, filepath.Join(src, "review.md"), "Review this change.\n")
	ok(t)(UpdatePlugin("legacy-kit"))
	ok(t)(ProjectPlugin(dir, "legacy-kit", []string{"pi"}))
	packages, _ := jsonOf(t, filepath.Join(dir, piSettingsRel))["packages"].([]any)
	if !slices.Contains(packages, any(pluginDir("legacy-kit"))) {
		t.Errorf("Pi package with prompts: %v", packages)
	}
}

func loadT(t *testing.T) *Library {
	t.Helper()
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// The Library lists the project's own Pi resources separately from the
// ones it placed, with the server's transport and without its credentials.
func TestProjectOwnResources(t *testing.T) {
	_, a, _ := pluginProjects(t)
	write(t, filepath.Join(a, ".pi/mcp.json"), `{"mcpServers": {"theirs": {"url": "https://x.test/mcp?key=private-project-token"}}}`)
	write(t, filepath.Join(a, ".agents/skills/own/SKILL.md"), "---\nname: own\ndescription: Mine.\n---\nbody\n")
	write(t, filepath.Join(a, ".pi/settings.json"), `{"packages":["npm:pi-own"]}`)
	ok(t)(ProjectPlugin(a, "acme-kit", []string{"pi"}))
	ok(t)(ProjectPi(a, "npm:pi-managed", "on"))

	own := View0(t).Projects[0].Own
	if got, want := own["servers"], (OwnResource{Name: "theirs", Path: ".pi/mcp.json", Agent: "pi", Transport: "http"}); !slices.Equal(got, []OwnResource{want}) {
		t.Errorf("own servers: %+v", got)
	}
	if got, want := own["skills"], (OwnResource{Name: "own", Path: ".agents/skills/own", Description: "Mine."}); !slices.Equal(got, []OwnResource{want}) {
		t.Errorf("own skills: %+v", got)
	}
	if got, want := own["pi"], (OwnResource{Name: "npm:pi-own", Path: ".pi/settings.json", Agent: "pi"}); !slices.Equal(got, []OwnResource{want}) {
		t.Errorf("own Pi packages: %+v", got)
	}
	b, err := json.Marshal(own)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "private-project-token") {
		t.Errorf("a credential went in the view: %s", b)
	}
}
