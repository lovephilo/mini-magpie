package library

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/plugin"
)

// Target is where one agent keeps each of the three: an empty path is
// something it has no user-wide place for.
type Target struct {
	Agent *agent.Agent
	// Instructions is the file the agent reads before every conversation;
	// Override, when present, takes precedence in Pi.
	Instructions, Override string
	MCP                    *mcpFile
	Skills                 string // the folder the agent finds skills in
	// SkillsAlso are agents whose skills this one reads as well, as
	// OpenCode reads Claude Code's.
	SkillsAlso []string
	// MCPVia is the extension the agent reads its MCP servers through, for
	// one that has none of its own.
	MCPVia string
	// Copy is set for agents that skip Windows junctions.
	Copy bool
	// Gone is an agent no longer installed here that still has what magpie
	// gave it (held): a sync only takes things out of it, as they are
	// unticked, and gives it nothing.
	Gone bool
	// SharedToo is an agent that reads ~/.agents/skills besides its own
	// folder from the installed version on
	SharedToo bool
}

func home() string { h, _ := os.UserHomeDir(); return h }

// targetOf is where a known agent keeps them, or nil for one magpie can't
// give any of them to.
func targetOf(a *agent.Agent) *Target {
	if a.Plugin != "" {
		return pluginTarget(a)
	}
	t := &Target{Agent: a}
	switch a.ID {
	case "pi":
		// PI_CODING_AGENT_DIR's, else ~/.pi/agent (agent.piDir). Pi reads
		// AGENTS.override.md there when it is there, else the first there
		// is of AGENTS.md, AGENTS.MD, CLAUDE.md and CLAUDE.MD
		// (loadContextFileFromDir in dist/core/resource-loader.js,
		// @earendil-works/pi-coding-agent 1.2.0; the older
		// @mariozechner/pi-coding-agent has the same order without the
		// override), so a CLAUDE.md of the user's own is the one to edit
		d := a.Dir
		t.Instructions = firstThere(d, "AGENTS.md", "AGENTS.MD", "CLAUDE.md", "CLAUDE.MD")
		t.Override = filepath.Join(d, "AGENTS.override.md")
		// Pi 0.99 reads MCP servers itself, from its mcp.json; before it,
		// and while an MCP extension replaces its own (pi-mcp-adapter,
		// pi-mcp-extension), each extension reads its own file (pimcp.go)
		v := piVersion(a)
		t.MCP, t.MCPVia = piMCP(home(), d, v, piGlobalRoots())
		t.Skills = filepath.Join(d, "skills")
		t.SharedToo = since(v, piSharedSince)
	default:
		return nil
	}
	return t
}

// firstThere is the first of names in dir that is there, as an agent that
// reads only the first of them finds it; the first name when none is.
func firstThere(dir string, names ...string) string {
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return filepath.Join(dir, n)
		}
	}
	return filepath.Join(dir, names[0])
}

// pluginMCP is each MCP format an agent plugin may name
// (agentplug.MCPFormats), by name.
var pluginMCP = map[string]mcpFormat{
	"alma": fmtAlma, "antigravity": fmtAntigravity, "claude": fmtClaude,
	"cline": fmtCline, "codex": fmtCodex, "commandcode": fmtCommandCode,
	"copilot": fmtCopilot, "crush": fmtCrush, "cursor": fmtCursor,
	"devin": fmtDevin, "gemini": fmtGemini, "goose": fmtGoose, "grok": fmtGrok,
	"hermes": fmtHermes, "kimi": fmtKimi, "omp": fmtOmp, "opencode": fmtOpenCode,
	"zed": fmtZed,
}

// pluginTarget is where an agent a plugin adds reads the Library's three,
// as its agent.library says; nil when it names none. A path that isn't
// absolute once ~ and $VAR are expanded is left out: relative to what, no
// one knows.
func pluginTarget(a *agent.Agent) *Target {
	list, _ := agentplug.List()
	var l agentplug.Places
	for _, p := range list {
		if p.Spec == a.Plugin {
			l = p.Desc.Library
			if l.MCP == p.Desc.Config {
				l.MCP = a.Path
			}
			break
		}
	}
	at := func(p string) string {
		if p == "" {
			return ""
		}
		if p = agent.PluginPath(p); !filepath.IsAbs(p) {
			return ""
		}
		return p
	}
	t := &Target{Agent: a, Instructions: at(l.Instructions), Skills: at(l.Skills), Copy: skipsJunctions(a.ID)}
	if f, ok := pluginMCP[l.MCPFormat]; ok && at(l.MCP) != "" {
		t.MCP = &mcpFile{Path: at(l.MCP), Format: f}
	}
	if t.Instructions == "" && t.MCP == nil && t.Skills == "" {
		return nil
	}
	return t
}

// Targets are the agents on this machine that magpie can give any of the
// three to, in the order the rest of magpie lists them.
func Targets() []*Target { return targets(false) }

// everyTarget is Targets with the agents gone for their CLI too: a folder
// an uninstall left behind is still that agent's own, which a project or
// an instruction set is never kept in.
func everyTarget() []*Target { return targets(true) }

func targets(gone bool) []*Target {
	var out []*Target
	for _, a := range agent.All() {
		if !a.Detected() || (!gone && a.CLIMissing()) {
			continue
		}
		if t := targetOf(a); t != nil && t.open() {
			out = append(out, t)
		}
	}
	readsWith(out)
	return out
}

// held are the agents not among have (Targets) — uninstalled, or gone for
// their CLI — that the library still gives something, or that hold a skill,
// server or hook magpie put there: each is listed on the rows of what it
// has, for that to be unticked and taken out of it, and on no other row
// (@jiahao_jayden on X: an agent that isn't installed was on every row). A
// sync gives them nothing new (Gone).
func (l *Library) held(have []*Target) []*Target {
	in := map[string]bool{}
	for _, t := range have {
		in[t.Agent.ID] = true
	}
	// what magpie wrote here, not a tick: one a synced library brought from
	// another computer for an agent this one never had is nothing to take
	// out of it, and listed on every row of the servers and skills ticked
	// for it (izhidigua on X: MCP listed the Claude family and Pi, which
	// aren't installed, and Skills didn't)
	has := func(id string) bool {
		a := l.Applied[id]
		return a != nil && (len(a.Skills) > 0 || len(a.MCP) > 0 || len(a.Env) > 0 || a.Router)
	}
	var out []*Target
	for _, a := range agent.All() {
		if in[a.ID] || !has(a.ID) {
			continue
		}
		in[a.ID] = true
		if t := targetOf(a); t != nil && t.open() {
			t.Gone = true
			out = append(out, t)
		}
	}
	return out
}

// junctionBlind are the agents that, on Windows, skip a junction in a
// skills folder while they take a folder or a symlink there: Go programs
// whose walk keeps an entry only when it IsDir or is a ModeSymlink, and Go
// from 1.23 lists a junction as neither but ModeIrregular. Antigravity,
// the app and agy alike (customizations' discoverInSubDirsFiltered, #5107,
// #6610), and Crush (internal/skills on fastwalk with Follow, which follows
// only a ModeSymlink). magpie's link on Windows is a junction when the
// user may not make a symlink (dirLink, #973), so these get copies there:
// GetAllSkills of Antigravity 2.30's language server and Crush 0.101's
// prompt list a skill in a folder or behind a symlink, and not one behind
// a junction.
var junctionBlind = []string{"agy", "antigravity", "crush"}

// linkOS is the system magpie's links are made on, runtime.GOOS but in a
// test.
var linkOS = runtime.GOOS

// skipsJunctions is whether the agent skips magpie's links in its skills
// folders on this system (junctionBlind).
func skipsJunctions(id string) bool {
	return linkOS == "windows" && slices.Contains(junctionBlind, id)
}

// Pi reads ~/.agents/skills starting in 0.54.0. A Pi whose version is
// unknown is given a link in its own skills folder as well.
const piSharedSince = "0.54.0"

// since is whether version v, when known, is at or after first.
func since(v, first string) bool { return v != "" && !agent.Newer(first, v) }

// readsSharedDir is whether the agent reads ~/.agents/skills besides its
// own folder, so a skill kept there reaches it whatever is ticked.
func (t *Target) readsSharedDir() bool {
	return t.SharedToo
}

// readsWith adds to each agent's SkillsAlso the agents whose folder it
// reads skills from too: one that is the very same folder (Kimi Code's,
// Goose's and Cindy's, all ~/.agents/skills), or ~/.agents/skills for one
// that reads it besides its own — a skill magpie gives there once, for
// any of them, every one of them has.
func readsWith(ts []*Target) {
	real := make([]string, len(ts))
	for i, t := range ts {
		if t.Skills != "" {
			real[i] = realDir(t.Skills)
		}
	}
	shared := realDir(sharedSkillsDir())
	for i, t := range ts {
		for j, o := range ts {
			if i == j || real[i] == "" || real[j] == "" || slices.Contains(t.SkillsAlso, o.Agent.ID) {
				continue
			}
			if real[j] == real[i] || real[j] == shared && t.readsSharedDir() {
				t.SkillsAlso = append(t.SkillsAlso, o.Agent.ID)
			}
		}
	}
}

// open leaves out of the target each place a file stands where a folder
// of it would be — another tool's ~/.dsh or ~/.gemini: nothing can be
// written there, and the agent isn't reading anything from it — and says
// whether any place is left.
func (t *Target) open() bool {
	if t.Instructions != "" && agent.Taken(filepath.Dir(t.Instructions)) {
		t.Instructions, t.Override = "", ""
	}
	if t.MCP != nil && slices.ContainsFunc(t.MCP.files(), func(p string) bool { return agent.Taken(filepath.Dir(p)) }) {
		t.MCP, t.MCPVia = nil, ""
	}
	if t.Skills != "" && agent.Taken(t.Skills) {
		t.Skills, t.SkillsAlso = "", nil
	}
	return t.Instructions != "" || t.MCP != nil || t.Skills != ""
}

func targetByID(id string) *Target {
	for _, t := range Targets() {
		if t.Agent.ID == id {
			return t
		}
	}
	return nil
}

// Takes is the id of the agent q names (its id, an alias, its name) when
// the library can give it kind — "instructions", "mcp" or "skills" — or
// why not: an agent it has no place for isn't recorded as getting it and
// then given nothing.
func Takes(q, kind string) (string, error) {
	a, err := agent.Find(q)
	if err != nil {
		return "", err
	}
	what := map[string]string{"instructions": "instructions", "mcp": "MCP servers", "skills": "skills"}[kind]
	// gone for its CLI, as Targets leaves it out (#2254): told so, not
	// recorded and then given nothing ("every agent already has it")
	if a.CLIMissing() {
		return "", fmt.Errorf("%s's CLI isn't installed here; nothing reads its %s until it is installed again%s", a.Name, what, takenBy(kind, what))
	}
	t := targetOf(a)
	var has bool
	if t != nil {
		switch kind {
		case "instructions":
			has = t.Instructions != ""
		case "mcp":
			has = t.MCP != nil
		case "skills":
			has = t.Skills != ""
		}
	}
	if !has {
		return "", fmt.Errorf("%s%s", noPlace(a, kind, what), takenBy(kind, what))
	}
	return a.ID, nil
}

// noPlace explains why an agent cannot receive this Library resource.
func noPlace(a *agent.Agent, kind, what string) string {
	if a.Plugin != "" {
		return fmt.Sprintf("%s's plugin (%s) says no place for %s: its agent.library.%s names none", a.Name, plugin.Name(a.Plugin), what, kind)
	}
	return fmt.Sprintf("%s has no user-wide place for %s that magpie knows of", a.Name, what)
}

// takenBy lists the agents here that kind can be given to.
func takenBy(kind, what string) string {
	var ids []string
	for _, t := range Targets() {
		if kind == "instructions" && t.Instructions != "" || kind == "mcp" && t.MCP != nil || kind == "skills" && t.Skills != "" {
			ids = append(ids, t.Agent.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return "\n  agents here that take " + what + ": " + strings.Join(ids, ", ")
}
