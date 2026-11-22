package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writePlugin writes a Claude Code plugin's folder: a skill, a subagent
// that names it, a hook on shell tools, a Stop hook, an MCP server, a
// slash command and a hook that isn't a command.
func writePlugin(t *testing.T, dir string) {
	t.Helper()
	write(t, filepath.Join(dir, ".claude-plugin/plugin.json"), `{"name":"acme-kit","version":"1.2.0","description":"Acme's review kit"}`)
	write(t, filepath.Join(dir, "skills/tdd/SKILL.md"), "---\nname: tdd\ndescription: Test first\n---\nWrite the test first.\n")
	write(t, filepath.Join(dir, "agents/reviewer.md"), "---\nname: reviewer\ndescription: Reviews a diff\nskills: tdd\n---\nYou review code.\n")
	write(t, filepath.Join(dir, "commands/ship.md"), "Ship it\n")
	write(t, filepath.Join(dir, "hooks/hooks.json"), `{"hooks":{
	  "PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"${CLAUDE_PLUGIN_ROOT}/scripts/lint.sh","timeout":20}]}],
	  "Stop":[{"hooks":[{"type":"command","command":"echo done"}]}],
	  "PreCompact":[{"hooks":[{"type":"command","command":"echo compacting"},{"type":"prompt","prompt":"x"}]}]}}`)
	write(t, filepath.Join(dir, ".mcp.json"), `{"mcpServers":{"acme-db":{"command":"${CLAUDE_PLUGIN_ROOT}/bin/db","args":["--data","${CLAUDE_PLUGIN_DATA}"],"env":{"K":"v"}}}}`)
}

func pluginAgents(t *testing.T, h string) {
	t.Helper()
	write(t, filepath.Join(h, ".claude/settings.json"), "{}\n")
	write(t, filepath.Join(h, ".codex/config.toml"), "")
	write(t, filepath.Join(h, ".config/opencode/opencode.json"), "{}\n")
}

func importedHook(t *testing.T, l *Library, bundle, event string) *Hook {
	t.Helper()
	for _, hook := range l.Hooks {
		if hook.Bundle == bundle && hook.Event == event {
			return hook
		}
	}
	t.Fatalf("plugin %s has no %s hook", bundle, event)
	return nil
}

func TestPluginImportCarryOnOffRemove(t *testing.T) {
	h := toySandbox(t)
	setPiVersion(t, "1.4.0")
	src := filepath.Join(t.TempDir(), "acme")
	writePlugin(t, src)

	p, err := ProbePlugins(src)
	if err != nil || len(p.Candidates) != 1 {
		t.Fatalf("probe: %v %+v", err, p)
	}
	c := p.Candidates[0]
	if c.Name != "acme-kit" || c.Skills != 1 || c.MCP != 1 || c.Hooks != 3 || c.Subagents != 1 || len(c.Left) != 2 {
		t.Fatalf("candidate: %+v", c)
	}

	res := ok(t)(InstallPlugins(src, nil, []string{"pi", "toy"}))
	if len(res.Installed) != 1 || res.Installed[0] != "acme-kit" {
		t.Fatalf("installed: %+v", res.Installed)
	}
	root := filepath.Join(Dir(), "plugins", "acme-kit")
	data := filepath.Join(Dir(), "plugin-data", "acme-kit")

	// every part is an ordinary item of its page, marked with the plugin
	v := View0(t)
	if len(v.Plugins) != 1 || v.Plugins[0].Name != "acme-kit" || v.Plugins[0].Version != "1.2.0" {
		t.Fatalf("plugins: %+v", v.Plugins)
	}
	if len(v.Skills) != 1 || v.Skills[0].Bundle != "acme-kit" {
		t.Fatalf("skills: %+v", v.Skills)
	}

	// Hooks and subagents keep their definitions in the Library.
	l := loaded(t)
	if got := l.subagent("reviewer"); got == nil || got.Bundle != "acme-kit" || got.Prompt != "You review code." || !slices.Equal(got.Skills, []string{"tdd"}) {
		t.Errorf("subagent: %+v", got)
	}
	lint := importedHook(t, l, "acme-kit", "after-tool")
	if strings.Trim(lint.Command, `"`) != root+"/scripts/lint.sh" || lint.Matcher != "shell" || lint.Timeout != 20 {
		t.Errorf("lint hook: %+v", lint)
	}
	if got := importedHook(t, l, "acme-kit", "turn-end").Command; got != "echo done" {
		t.Errorf("turn-end command: %q", got)
	}
	if got := importedHook(t, l, "acme-kit", "claude:PreCompact").Command; got != "echo compacting" {
		t.Errorf("PreCompact command: %q", got)
	}

	placed := func(agentID, skillPath string, want bool) {
		t.Helper()
		if want {
			if !ours(skillPath, "tdd") {
				t.Errorf("%s has no library skill at %s", agentID, skillPath)
			}
		} else if _, err := os.Lstat(skillPath); !os.IsNotExist(err) {
			t.Errorf("%s still has its skill at %s: %v", agentID, skillPath, err)
		}
		target := targetByID(agentID)
		if target == nil || target.MCP == nil {
			t.Fatalf("%s has no MCP test target", agentID)
		}
		servers, err := target.MCP.read()
		if err != nil {
			t.Fatal(err)
		}
		s := servers["acme-db"]
		if !want {
			if s != nil {
				t.Errorf("%s still has the plugin's server: %+v", agentID, s)
			}
			return
		}
		if s == nil || s.Command != root+"/bin/db" || !slices.Equal(s.Args, []string{"--data", data}) {
			t.Errorf("%s's server lacks the plugin's folders: %+v", agentID, s)
		}
	}
	piSkill, toySkill := filepath.Join(h, ".pi/agent/skills/tdd"), filepath.Join(h, ".toy/skills/tdd")
	placed("pi", piSkill, true)
	placed("toy", toySkill, true)
	if _, err := os.Stat(data); err != nil {
		t.Errorf("data folder: %v", err)
	}

	// Turning off withdraws placed resources and retains the definitions.
	ok(t)(PluginOn("acme-kit", false))
	placed("pi", piSkill, false)
	placed("toy", toySkill, false)
	if v := View0(t); len(v.Skills) != 1 || len(v.Servers) != 1 || len(v.Hooks) != 3 || len(v.Subagents) != 1 || len(v.Plugins) != 1 || !v.Plugins[0].Off {
		t.Fatalf("off keeps the parts in the library: %+v", v)
	}

	// Give the plugin to one target when switching it back on.
	ok(t)(PluginAgents("acme-kit", []string{"toy"}))
	ok(t)(PluginOn("acme-kit", true))
	placed("pi", piSkill, false)
	placed("toy", toySkill, true)

	// removed: nothing of it is left, in an agent or the library
	ok(t)(RemovePlugin("acme-kit"))
	v = View0(t)
	if len(v.Plugins)+len(v.Skills)+len(v.Servers)+len(v.Hooks)+len(v.Subagents) != 0 {
		t.Errorf("left after remove: %+v", v)
	}
	if _, err := os.Stat(root); err == nil {
		t.Errorf("its folder stays")
	}
	placed("toy", toySkill, false)
}

// The user's own items by the same names are never written over, and a
// plugin never takes them for its own.
func TestPluginNameClashKeepsTheUsersOwn(t *testing.T) {
	h := sandbox(t)
	setPiVersion(t, "1.4.0")
	mcpFile := filepath.Join(h, ".pi/agent/mcp.json")
	ok(t)(SaveServer("", Server{Name: "acme-db", Transport: "stdio", Command: "mine", Agents: []string{"pi"}}))
	src := filepath.Join(t.TempDir(), "acme")
	writePlugin(t, src)
	res := ok(t)(InstallPlugins(src, nil, []string{"pi"}))
	if len(res.Skipped) == 0 {
		t.Fatalf("nothing said about the clash")
	}
	v := View0(t)
	var own, theirs int
	for _, s := range v.Servers {
		if s.Name == "acme-db" && s.Bundle == "" && s.Command == "mine" {
			own++
		}
		if s.Name == "acme-kit-acme-db" && s.Bundle == "acme-kit" {
			theirs++
		}
	}
	if own != 1 || theirs != 1 {
		t.Fatalf("servers: %+v", v.Servers)
	}
	if servers := piServers(t, mcpFile); servers["acme-db"]["command"] != "mine" || servers["acme-kit-acme-db"]["command"] != pluginDir("acme-kit")+"/bin/db" {
		t.Errorf("Pi's servers after import: %+v", servers)
	}
	ok(t)(RemovePlugin("acme-kit"))
	if v := View0(t); len(v.Servers) != 1 || v.Servers[0].Command != "mine" {
		t.Errorf("remove took the user's own: %+v", v.Servers)
	}
	if servers := piServers(t, mcpFile); len(servers) != 1 || servers["acme-db"]["command"] != "mine" {
		t.Errorf("Pi's servers after remove: %+v", servers)
	}
}

// A marketplace lists several plugins, each a folder in it; one picked is
// installed, and an update reads it again from the same place keeping
// where it was given.
func TestPluginMarketplaceAndUpdate(t *testing.T) {
	h := sandbox(t)
	setPiVersion(t, "1.4.0")
	mk := filepath.Join(t.TempDir(), "market")
	write(t, filepath.Join(mk, ".claude-plugin/marketplace.json"), `{"name":"m","plugins":[
	  {"name":"one","source":"./plugins/one","description":"First"},
	  {"name":"two","source":"./plugins/two"},
	  {"name":"far","source":{"source":"github","repo":"o/r"}},
	  {"name":"out","source":"../../etc"}]}`)
	write(t, filepath.Join(mk, "plugins/one/skills/a/SKILL.md"), "---\nname: a\ndescription: A\n---\nA\n")
	write(t, filepath.Join(mk, "plugins/two/.mcp.json"), `{"two-srv":{"url":"https://example.com/mcp"}}`)

	p, err := ProbePlugins(mk)
	if err != nil || len(p.Candidates) != 4 || p.Marketplace != "m" {
		t.Fatalf("probe: %v %+v", err, p)
	}
	if !p.Candidates[2].Remote || len(p.Candidates[3].Left) == 0 {
		t.Fatalf("candidates: %+v", p.Candidates)
	}
	if _, err := InstallPlugins(mk, nil, nil); err == nil {
		t.Fatalf("a marketplace with no pick installs nothing")
	}
	ok(t)(InstallPlugins(mk, []string{"one", "two"}, []string{"pi"}))
	v := View0(t)
	if len(v.Plugins) != 2 || v.Plugins[0].Description != "First" || len(v.Skills) != 1 || len(v.Servers) != 1 || v.Servers[0].Transport != "http" {
		t.Fatalf("%+v", v)
	}
	if !given(h, ".pi/agent", "a") || piServers(t, filepath.Join(h, ".pi/agent/mcp.json"))["two-srv"]["url"] != "https://example.com/mcp" {
		t.Error("Pi didn't get both plugins' resources")
	}
	ok(t)(PluginOn("one", false))
	write(t, filepath.Join(mk, "plugins/one/skills/b/SKILL.md"), "---\nname: b\ndescription: B\n---\nB\n")
	ok(t)(UpdatePlugin("one"))
	v = View0(t)
	if len(v.Skills) != 2 || !v.Plugins[0].Off || !slices.Equal(v.Plugins[0].Agents, []string{"pi"}) {
		t.Fatalf("update keeps off and agents: %+v", v.Plugins[0])
	}
	for _, s := range v.Skills {
		if len(s.Agents) != 0 || given(h, ".pi/agent", s.Name) {
			t.Errorf("%s was given to an agent while off: %v", s.Name, s.Agents)
		}
	}
}

func TestPluginRefusesWhatIsNone(t *testing.T) {
	sandbox(t)
	empty := t.TempDir()
	if _, err := ProbePlugins(empty); err == nil {
		t.Errorf("an empty folder is no plugin")
	}
	if _, err := ProbePlugins("-oProxyCommand=x"); err == nil {
		t.Errorf("an option isn't an address")
	}
	cmds := t.TempDir()
	write(t, filepath.Join(cmds, "commands/x.md"), "x")
	if _, err := InstallPlugins(cmds, nil, nil); err == nil {
		t.Errorf("a plugin of slash commands only has nothing to carry")
	}
}

// View0 is the page's view of the library.
func View0(t *testing.T) *View {
	t.Helper()
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// @AXmake110 on X: the Claude plugins page shows a chip for each Claude
// Code config folder (claude#magpie-desktop), and turning the plugin off
// for one answered `agent "claude#magpie-desktop": not an agent's id`.
// Every route that takes an agent's id takes a profile's: the plugin's
// agents, an agent's own instructions and how it is given skills.
func TestLibraryTakesAProfilesAgentID(t *testing.T) {
	h := sandbox(t, "claude")
	pluginAgents(t, h)
	write(t, filepath.Join(h, ".claude-magpie-desktop/settings.json"), "{}\n")
	const prof = "claude#magpie-desktop"
	src := filepath.Join(t.TempDir(), "acme")
	writePlugin(t, src)
	ok(t)(InstallPlugins(src, nil, []string{"claude", prof}))
	skill := filepath.Join(h, ".claude-magpie-desktop/skills/tdd")
	if _, err := os.Lstat(skill); !os.IsNotExist(err) {
		t.Fatalf("the uninstalled profile was given a skill: %v", err)
	}

	// off for the profile alone
	ok(t)(PluginAgents("acme-kit", []string{"claude"}))
	if _, err := os.Lstat(skill); err == nil {
		t.Errorf("the skill stays in the profile it was turned off for")
	}
	if _, err := os.Lstat(filepath.Join(h, ".claude/skills/tdd")); err != nil {
		t.Errorf("claude's own skill went too: %v", err)
	}
	// and on again
	ok(t)(PluginAgents("acme-kit", []string{"claude", prof}))
	if v := View0(t); len(v.Plugins) != 1 || !slices.Contains(v.Plugins[0].Agents, prof) {
		t.Fatalf("legacy profile assignment was dropped: %+v", v.Plugins)
	}

	ok(t)(SetSkillHow(prof, HowCopy))
	extra := "Answer in Chinese."
	ok(t)(SaveInstructions(InstructionsChange{Extra: map[string]*string{prof: &extra}}))
	if got := strings.TrimSpace(read(t, extraPath(prof))); got != extra {
		t.Errorf("the profile's own instructions: %q", got)
	}

	for _, id := range []string{"claude", "codex@wsl:Ubuntu-24.04", prof, "hermes#work", "omp#work@wsl:Ubuntu"} {
		if err := checkAgent(id); err != nil {
			t.Errorf("%s refused: %v", id, err)
		}
	}
	for _, id := range []string{"claude#", "#work", "claude#../x", "claude#a/b", `claude#a\b`, "claude#a#b", "claude#.x"} {
		if checkAgent(id) == nil {
			t.Errorf("%q taken for an agent's id", id)
		}
	}
}
