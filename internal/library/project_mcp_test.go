package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tidwall/jsonc"
)

// mcpProject is a sandbox with two library servers on no agent and a
// project folder with a .gitignore and the user's .pi/mcp.json.
func mcpProject(t *testing.T, plugins ...string) (h, proj string) {
	h = sandbox(t, plugins...)
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "fs"}}))
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://docs.example/mcp"}))
	proj = filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(proj, ".gitignore"), "node_modules/\n")
	gitInit(t, proj)
	write(t, filepath.Join(proj, ".pi", "mcp.json"), `{
  // the team's own
  "mcpServers": {"team": {"command": "team-mcp"}},
  "other": 1
}
`)
	ok(t)(AddProject(proj))
	return h, proj
}

func jsonOf(t *testing.T, p string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(jsonc.ToJSON([]byte(read(t, p))), &m); err != nil {
		t.Fatalf("%s: %v\n%s", p, err, read(t, p))
	}
	return m
}

func servers(t *testing.T, p, key string) map[string]any {
	t.Helper()
	m, _ := jsonOf(t, p)[key].(map[string]any)
	return m
}

func TestProjectServers(t *testing.T) {
	h, proj := mcpProject(t)
	global := filepath.Join(h, ".pi", "agent", "mcp.json")
	globalBefore := read(t, global)

	ok(t)(ProjectServer(proj, "fs", []string{"pi"}))
	ok(t)(ProjectServer(proj, "docs", []string{"pi"}))

	mcp := filepath.Join(proj, ".pi", "mcp.json")
	s := servers(t, mcp, "mcpServers")
	if s["team"] == nil || s["fs"] == nil || s["docs"] == nil {
		t.Fatalf("project MCP servers: %v", s)
	}
	if fs := s["fs"].(map[string]any); fs["command"] != "npx" || fs["type"] != nil {
		t.Errorf("fs: %v", fs)
	}
	if !strings.Contains(read(t, mcp), "the team's own") || jsonOf(t, mcp)["other"] != float64(1) {
		t.Errorf("project MCP file lost the user's configuration:\n%s", read(t, mcp))
	}
	if read(t, global) != globalBefore {
		t.Error("Pi's user-wide file was written")
	}
	if g := excluded(t, proj); strings.Contains(g, "/.pi/mcp.json") {
		t.Errorf("info/exclude lists the user's MCP file:\n%s", g)
	}
	v, _ := Read(nil)
	if len(v.Projects) != 1 || !slices.Equal(v.Projects[0].Wrote[".pi/mcp.json"], []string{"docs", "fs"}) {
		t.Errorf("view: %+v", v.Projects)
	}

	ok(t)(SaveServer("docs", Server{Name: "manual", Transport: "http", URL: "https://docs.example/mcp"}))
	if s := servers(t, mcp, "mcpServers"); s["docs"] != nil || s["manual"] == nil {
		t.Errorf("after rename: %v", s)
	}

	ok(t)(RemoveProject(proj, false))
	if s := servers(t, mcp, "mcpServers"); len(s) != 1 || s["team"] == nil {
		t.Errorf("project MCP servers after removal: %v", s)
	}
	if v, _ := Read(nil); len(v.Projects) != 0 {
		t.Errorf("projects: %+v", v.Projects)
	}
}

// A server by the name that magpie didn't write is the user's: it's left
// as it is, and said so.
func TestProjectServerNotOurs(t *testing.T) {
	_, proj := mcpProject(t)
	mcp := filepath.Join(proj, ".pi", "mcp.json")
	write(t, mcp, `{"mcpServers": {"fs": {"command": "mine"}}}`)
	r, err := ProjectServer(proj, "fs", []string{"pi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) != 1 || r.Problems[0].What != "project:mcp:fs" {
		t.Errorf("problems: %+v", r.Problems)
	}
	if fs := servers(t, mcp, "mcpServers")["fs"].(map[string]any); fs["command"] != "mine" {
		t.Errorf("fs: %v", fs)
	}
	// taken away again: the user's is still left alone
	ok(t)(ProjectServer(proj, "fs", nil))
	if s := servers(t, mcp, "mcpServers"); s["fs"] == nil {
		t.Error("the user's fs was taken out")
	}
}

// What the user adds to a file magpie made keeps it, out of info/exclude.
func TestProjectServerFileKept(t *testing.T) {
	_, proj := mcpProject(t)
	p := filepath.Join(proj, ".pi", "mcp.json")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	ok(t)(ProjectServer(proj, "fs", []string{"pi"}))
	if g := excluded(t, proj); !strings.Contains(g, "/.pi/mcp.json\n") {
		t.Errorf("info/exclude: %q", g)
	}
	write(t, p, strings.Replace(read(t, p), `"mcpServers"`, `"theirs": true, "mcpServers"`, 1))
	ok(t)(ProjectServer(proj, "fs", nil))
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if s := servers(t, p, "mcpServers"); len(s) != 0 || jsonOf(t, p)["theirs"] != true {
		t.Errorf("%s:\n%s", p, read(t, p))
	}
	if g := excluded(t, proj); strings.Contains(g, "/.pi/mcp.json") {
		t.Errorf("info/exclude: %q", g)
	}
}

func TestProjectServerChecks(t *testing.T) {
	_, proj := mcpProject(t)
	if _, err := ProjectServer(proj, "fs", []string{"goose"}); err == nil {
		t.Error("an agent with no project file was taken")
	}
	if _, err := ProjectServer(proj, "nope", []string{"pi"}); err == nil {
		t.Error("a server not in the library was taken")
	}
	ok(t)(SaveServer("", Server{Name: "events", Transport: "sse", URL: "https://x.example/sse"}))
	r, err := ProjectServer(proj, "events", []string{"pi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) != 1 || !strings.Contains(r.Problems[0].Error, "SSE") {
		t.Errorf("problems: %+v", r.Problems)
	}
	if s := servers(t, filepath.Join(proj, ".pi", "mcp.json"), "mcpServers"); s["events"] != nil {
		t.Errorf("Pi got an SSE server: %v", s)
	}
	// Removing a server from the library removes its project assignment too.
	ok(t)(RemoveServer("events"))
	if v, _ := Read(nil); v.Projects[0].Servers["events"] != nil {
		t.Errorf("view: %+v", v.Projects[0].Servers)
	}
}

// Old projects can retain an MCP file and its ownership record from an
// agent that the Library no longer writes. Applying Pi leaves both intact.
func TestProjectServersWithRetiredFormat(t *testing.T) {
	_, proj := mcpProject(t)
	const rel = ".zcode/config.json"
	file := filepath.Join(proj, filepath.FromSlash(rel))
	const before = "{\"mcp\":{\"servers\":{\"fs\":{\"command\":\"old-cmd\"}}}}"
	write(t, file, before)
	ok(t)(change(func(l *Library) error {
		p := l.project(proj)
		p.Servers = map[string][]string{"fs": {"zcode"}}
		p.Wrote = map[string][]string{rel: {"fs"}}
		return nil
	}))
	ok(t)(ProjectServer(proj, "docs", []string{"pi"}))

	if got := read(t, file); got != before {
		t.Errorf("old MCP file was written: %s", got)
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Projects) != 1 {
		t.Fatalf("projects: %+v", v.Projects)
	}
	p := v.Projects[0]
	if !slices.Equal(p.Servers["fs"], []string{"zcode"}) || !slices.Equal(p.Wrote[rel], []string{"fs"}) {
		t.Errorf("old choices or ownership were dropped: %+v", p)
	}
	if !slices.Equal(p.Wrote[".pi/mcp.json"], []string{"docs"}) {
		t.Errorf("Pi ownership: %v", p.Wrote)
	}
}

// #514: a project removed with keep goes off magpie's list alone; the
// skills and servers magpie put in it, and its .gitignore lines, stay.
func TestRemoveProjectKeep(t *testing.T) {
	h, proj := mcpProject(t)
	src := filepath.Join(h, "src")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(src, []string{"pdf"}, nil))
	ok(t)(ProjectSkill(proj, "pdf", []string{"pi"}))
	ok(t)(ProjectServer(proj, "fs", []string{"pi"}))
	files := map[string]string{}
	for _, f := range []string{".pi/mcp.json", ".gitignore"} {
		files[f] = read(t, filepath.Join(proj, f))
	}

	ok(t)(RemoveProject(proj, true))
	if v, _ := Read(nil); len(v.Projects) != 0 {
		t.Errorf("projects: %+v", v.Projects)
	}
	check := func(when string) {
		t.Helper()
		for f, was := range files {
			if got := read(t, filepath.Join(proj, f)); got != was {
				t.Errorf("%s: %s changed:\n%s\nwas:\n%s", when, f, got, was)
			}
		}
		for _, e := range []string{".agents/skills/pdf"} {
			if _, err := os.Stat(filepath.Join(proj, e, "SKILL.md")); err != nil {
				t.Errorf("%s: %s: %v", when, e, err)
			}
		}
	}
	check("removed")
	// nothing magpie does later takes them out
	ok(t)(Sync())
	ok(t)(RemoveServer("fs"))
	check("later")
}
