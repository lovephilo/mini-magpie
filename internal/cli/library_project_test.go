package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentenv"
	"github.com/lovephilo/mini-magpie/internal/library"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// projectSandbox is a sandbox HOME with Pi installed,
// a library with the skills pdf, docx and xlsx given to no agent, and a
// project folder app, the folder the test runs in.
func projectSandbox(t *testing.T) (proj string) {
	t.Helper()
	h := t.TempDir()
	for k, v := range map[string]string{"HOME": h, "USERPROFILE": h, "XDG_CONFIG_HOME": filepath.Join(h, ".config"), "XDG_STATE_HOME": "", "APPDATA": "", "LOCALAPPDATA": "", "PATH": filepath.Join(h, "bin")} {
		t.Setenv(k, v)
	}
	for _, k := range agentenv.Vars {
		t.Setenv(k, "")
	}
	put := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePiLibraryFixture(t)
	src := filepath.Join(h, "src")
	for _, n := range []string{"pdf", "docx", "xlsx"} {
		put(filepath.Join(src, n, "SKILL.md"), "---\nname: "+n+"\ndescription: "+n+"\n---\n")
	}
	if _, err := library.InstallSkills(src, []string{"pdf", "docx", "xlsx"}, []string{}); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	proj = filepath.Join(work, "app")
	put(filepath.Join(proj, ".gitignore"), "node_modules/\n")
	if p, err := filepath.EvalSymlinks(proj); err == nil {
		proj = p
	}
	t.Chdir(proj)
	return proj
}

func writePiLibraryFixture(t *testing.T) {
	t.Helper()
	h := os.Getenv("HOME")
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(h, ".pi", "agent"))
	writeHomeFile(t, filepath.Join(".pi", "agent", "settings.json"), "{}\n")
	bin := filepath.Join(h, "bin", "pi")
	testenv.Program(t, bin, "#!/bin/sh\necho 1.2.0\n")
	writeHomeFile(t, filepath.Join("bin", "pi.exe"), "")
	t.Setenv("PATH", filepath.Dir(bin))
}

func writeProjectFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func projectOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	err = libraryCmd(append([]string{"library", "project"}, args...))
	w.Close()
	os.Stdout = old
	out := <-done
	r.Close()
	return out, err
}

func linkTo(t *testing.T, p, name string) bool {
	t.Helper()
	if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true // a junction, or a copy where none can be made
	}
	target, err := os.Readlink(p)
	return err == nil && filepath.Base(target) == name
}

// magpie library project … (#5193, Sephiro_Lan on X): a folder added, given
// skills, a skill's agents changed and the skills taken away from a
// terminal, written as the window's Library › Projects page writes them:
// links in the folders the agents read, the project's .gitignore left as
// it is.
func TestLibraryProjectCmd(t *testing.T) {
	proj := projectSandbox(t)
	must := func(args ...string) string {
		t.Helper()
		out, err := projectOut(t, args...)
		if err != nil {
			t.Fatalf("library project %v: %v\n%s", args, err, out)
		}
		return out
	}
	refused := func(args ...string) {
		t.Helper()
		if out, err := projectOut(t, args...); err == nil {
			t.Errorf("library project %v was taken:\n%s", args, out)
		}
	}

	refused("skill", "add", ".", "pdf") // not a project yet
	must("add", ".")
	refused("add", ".")             // a project already
	refused("add", proj, "--force") // an unknown flag
	refused("add", "--force")       // not a folder
	refused("nope")                 // an unknown command
	refused("skill", "nope", ".", "pdf")
	if out := must(); !strings.Contains(out, "app") || !strings.Contains(out, "no skills yet") {
		t.Errorf("list:\n%s", out)
	}

	// with no agents=, Pi is picked from the detected agents that read project skills
	must("skill", "add", ".", "pdf", "docx")
	for _, e := range []string{".agents/skills/pdf", ".agents/skills/docx"} {
		if !linkTo(t, filepath.Join(proj, e), filepath.Base(e)) {
			t.Errorf("%s isn't a link to the library's", e)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(proj, ".gitignore")); string(b) != "node_modules/\n" {
		t.Errorf(".gitignore:\n%s", b)
	}
	refused("skill", "add", ".", "nope")              // no such skill
	refused("skill", "add", ".", "xlsx", "agents=zz") // no such agent
	refused("skill", "add", ".", "xlsx", "--yes")     // an unknown flag

	// a folder there that isn't magpie's is left as it is, and said
	own := filepath.Join(proj, ".agents/skills/xlsx")
	if err := os.MkdirAll(own, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := projectOut(t, "skill", "add", ".", "xlsx", "agents=pi")
	if err == nil || !strings.Contains(out, "xlsx") || !strings.Contains(out, "isn't magpie's") {
		t.Errorf("a folder of the user's in the way: %v\n%s", err, out)
	}
	if fi, err := os.Lstat(own); err != nil || !fi.IsDir() {
		t.Errorf("the user's folder was touched: %v", err)
	}

	// Changing the targets to none removes the skill from the project.
	must("skill", "agents", ".", "pdf", "none")
	if _, err := os.Lstat(filepath.Join(proj, ".agents/skills/pdf")); !os.IsNotExist(err) {
		t.Errorf(".agents/skills/pdf is still there: %v", err)
	}
	var v library.ProjectView
	if err := json.Unmarshal([]byte(must("skills", ".", "--json")), &v); err != nil {
		t.Fatal(err)
	}
	if _, has := v.Skills["pdf"]; has || !slices.Equal(v.Skills["docx"], []string{"pi"}) {
		t.Errorf("skills: %+v", v.Skills)
	}

	refused("skill", "rm", ".", "nope") // not the project's
	must("skill", "rm", ".", "docx", "xlsx")
	for _, e := range []string{".agents/skills/pdf", ".agents/skills/docx"} {
		if _, err := os.Lstat(filepath.Join(proj, e)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", e, err)
		}
	}
	if fi, err := os.Lstat(own); err != nil || !fi.IsDir() {
		t.Errorf("the user's folder was taken: %v", err)
	}

	// copies in place of links
	must("copy", ".", "on")
	must("skill", "add", ".", "pdf", "agents=pi")
	if fi, err := os.Lstat(filepath.Join(proj, ".agents/skills/pdf")); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Errorf("not a copy: %v", err)
	}
	refused("copy", ".", "maybe")

	must("rm", ".")
	if _, err := os.Lstat(filepath.Join(proj, ".agents/skills/pdf")); !os.IsNotExist(err) {
		t.Errorf("magpie’s project skill is still there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(proj, ".gitignore")); string(b) != "node_modules/\n" {
		t.Errorf(".gitignore after: %q", b)
	}
	refused("rm", ".")
}

// --keep-files takes the project off the list and leaves what magpie
// placed there, as the page's "keep its skills" box does.
func TestLibraryProjectRmKeep(t *testing.T) {
	proj := projectSandbox(t)
	for _, args := range [][]string{{"add", proj}, {"skill", "add", proj, "pdf", "agents=pi"}, {"rm", proj, "--keep-files"}} {
		if out, err := projectOut(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	if !linkTo(t, filepath.Join(proj, ".agents/skills/pdf"), "pdf") {
		t.Error("--keep-files took the skill out")
	}
	if dir, _ := library.ProjectAt(proj); dir != "" {
		t.Error("still a project")
	}
}

func TestLibraryProjectHelp(t *testing.T) {
	for _, args := range [][]string{{"library", "project", "--help"}, {"library", "projects", "-h"}} {
		if !helpAsked(args) || !strings.Contains(helpFor(args), "project skill add <dir>") {
			t.Errorf("%v: %q", args, helpFor(args))
		}
	}
	if !strings.Contains(helpFor([]string{"library", "--help"}), "magpie library project") {
		t.Error("library's usage doesn't name project")
	}
}

// magpie library project instructions … (VictorHong1022 on X): a
// project's own instructions set from a terminal go, between magpie's two
// lines, into the file each agent reads in the project, the user's own
// text there untouched, first to every agent here that reads one (the
// shared instructions are on for none); an agent with no such file is
// refused, and none takes them out.
func TestLibraryProjectInstructionsCmd(t *testing.T) {
	proj := projectSandbox(t)
	must := func(args ...string) string {
		t.Helper()
		out, err := projectOut(t, args...)
		if err != nil {
			t.Fatalf("library project %v: %v\n%s", args, err, out)
		}
		return out
	}
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(proj, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return string(b)
	}
	if err := os.WriteFile(filepath.Join(proj, "AGENTS.md"), []byte("Mine.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	must("add", ".")
	if out := must("instructions", "."); !strings.Contains(out, "No instructions") {
		t.Errorf("show:\n%s", out)
	}
	must("instructions", ".", "text", "Use", "pnpm", "here.")
	part := "<!-- magpie:begin · written by magpie from its Library -->\nUse pnpm here.\n<!-- magpie:end -->\n"
	if got := read("AGENTS.md"); got != "Mine.\n\n"+part {
		t.Errorf("AGENTS.md = %q", got)
	}
	var v struct {
		Agents []string `json:"agents"`
		Files  []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(must("instructions", ".", "--json")), &v); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v.Agents, []string{"pi"}) || !slices.Equal(v.Files, []string{"AGENTS.md"}) {
		t.Errorf("--json: %+v", v)
	}
	if out, err := projectOut(t, "instructions", ".", "agents", "zed"); err == nil {
		t.Errorf("zed was taken:\n%s", out)
	}
	must("instructions", ".", "agents", "none")
	if got := read("AGENTS.md"); got != "Mine.\n" {
		t.Errorf("AGENTS.md after none = %q", got)
	}
}

// A Pi project's MCP server changes keep the user's separate entry.
func TestLibraryProjectServerCmd(t *testing.T) {
	proj := projectSandbox(t)
	if _, err := library.SaveServer("", library.Server{Name: "docs", Transport: "stdio", Command: "npx", Args: []string{"-y", "docs-mcp"}, Agents: []string{}}); err != nil {
		t.Fatal(err)
	}
	own := `{"mcpServers":{"mine":{"command":"mine"}}}`
	writeProjectFixture(t, filepath.Join(proj, ".pi/mcp.json"), own)
	must := func(args ...string) string {
		t.Helper()
		out, err := projectOut(t, args...)
		if err != nil {
			t.Fatalf("library project %v: %v\n%s", args, err, out)
		}
		return out
	}
	refused := func(args ...string) {
		t.Helper()
		if out, err := projectOut(t, args...); err == nil {
			t.Errorf("library project %v was taken:\n%s", args, out)
		}
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(proj, rel))
		return string(b)
	}
	must("add", ".")
	refused("server", "add", ".", "nope")
	refused("server", "add", ".", "docs", "agents=zz")
	refused("server", "add", ".", "docs", "--yes")
	refused("server", "rm", ".", "docs") // not in it

	must("server", "add", ".", "docs", "agents=pi")
	if got := read(".pi/mcp.json"); !strings.Contains(got, "docs-mcp") || !strings.Contains(got, `"mine"`) {
		t.Errorf(".mcp.json:\n%s", got)
	}
	if out := must("server", "."); !strings.Contains(out, "docs") || !strings.Contains(out, "pi") {
		t.Errorf("list:\n%s", out)
	}
	out := must("server", "list", ".", "--json")
	var js struct {
		Servers map[string][]string `json:"servers"`
	}
	if err := json.Unmarshal([]byte(out), &js); err != nil || len(js.Servers["docs"]) != 1 {
		t.Errorf("--json %v:\n%s", err, out)
	}
	must("server", "agents", ".", "docs", "Pi")
	if got := read(".pi/mcp.json"); !strings.Contains(got, "docs-mcp") {
		t.Errorf(".pi/mcp.json after agents:\n%s", got)
	}
	must("server", "rm", ".", "docs")
	if got := read(".pi/mcp.json"); strings.Contains(got, "docs-mcp") || !strings.Contains(got, `"mine"`) {
		t.Errorf(".mcp.json after rm:\n%s", got)
	}
}

// magpie library project pi (#7249): add, off, on, rm, adopt and list, and
// the project's own package left as it is.
func TestLibraryProjectPiCmd(t *testing.T) {
	proj := projectSandbox(t)
	if err := os.MkdirAll(filepath.Join(proj, ".pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	own := `{"packages":["npm:pi-own"]}`
	if err := os.WriteFile(filepath.Join(proj, ".pi", "settings.json"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	must := func(args ...string) string {
		t.Helper()
		out, err := projectOut(t, args...)
		if err != nil {
			t.Fatalf("library project %v: %v\n%s", args, err, out)
		}
		return out
	}
	read := func() string {
		b, _ := os.ReadFile(filepath.Join(proj, ".pi", "settings.json"))
		return strings.Join(strings.Fields(string(b)), "")
	}
	must("add", ".")
	for _, bad := range [][]string{{"pi", "add", ".", "--evil"}, {"pi", "add", ".", "-x"}, {"pi", "add", ".", "./local dir"}, {"pi", "add", ".", "npm:pi-own"}} {
		if out, err := projectOut(t, bad...); err == nil {
			t.Errorf("library project %v was taken:\n%s", bad, out)
		}
	}
	must("pi", "add", ".", "npm:pi-demo")
	if got := read(); !strings.Contains(got, `"npm:pi-own"`) || !strings.Contains(got, `"npm:pi-demo"`) {
		t.Errorf("add: %s", got)
	}
	must("pi", "off", ".", "npm:pi-demo")
	if got := read(); !strings.Contains(got, `"extensions":[]`) {
		t.Errorf("off: %s", got)
	}
	out := must("pi", ".", "--json")
	if !strings.Contains(out, `"by": "project"`) || !strings.Contains(out, `"state": "off"`) {
		t.Errorf("list:\n%s", out)
	}
	must("pi", "on", ".", "npm:pi-demo")
	must("pi", "adopt", ".", "npm:pi-own")
	must("pi", "rm", ".", "npm:pi-demo", "npm:pi-own")
	if got := read(); got != own {
		t.Errorf("rm: %s", got)
	}
}

// The project plugin command lists and assigns Library plugins. Their
// parts go where each selected agent reads project resources. Unknown
// names and flags are rejected before the project is changed.
func TestLibraryProjectPluginCmd(t *testing.T) {
	proj := projectSandbox(t)
	put := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(t.TempDir(), "kit")
	put(filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"kit","version":"1.0.0"}`)
	put(filepath.Join(src, "skills/tdd/SKILL.md"), "---\nname: tdd\ndescription: Test first\n---\nWrite the test first.\n")
	if _, err := library.InstallPlugins(src, nil, []string{}); err != nil {
		t.Fatal(err)
	}
	must := func(args ...string) string {
		t.Helper()
		out, err := projectOut(t, args...)
		if err != nil {
			t.Fatalf("library project %v: %v\n%s", args, err, out)
		}
		return out
	}
	must("add", ".")
	for _, bad := range [][]string{
		{"plugin", "on", ".", "nope"},         // no such plugin
		{"plugin", "on", ".", "kit", "--yes"}, // an unknown flag
		{"plugin", "on", ".", "--help=kit"},
		{"plugin", "on", ".", "kit", "agents=zz"},
		{"plugin", "on", "--yes", "kit"},
		{"plugin", "off", ".", "kit"}, // not on in it
		{"plugin", "nope", "."},       // an unknown verb
	} {
		if out, err := projectOut(t, bad...); err == nil {
			t.Errorf("library project %v was taken:\n%s", bad, out)
		}
	}

	must("plugin", "on", ".", "kit", "agents=pi")
	if _, err := os.Stat(filepath.Join(proj, ".agents/skills/tdd/SKILL.md")); err != nil {
		t.Error("kit's skill isn't in the project")
	}
	v, err := library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	p := projectView(v, proj)
	if p == nil || !slices.Equal(p.Plugins["kit"], []string{"pi"}) {
		t.Fatalf("project: %+v", p)
	}

	var listed struct {
		Items []struct {
			Name, Source string
			On           bool
			Agents       []string
		}
	}
	if err := json.Unmarshal([]byte(must("plugin", ".", "--json")), &listed); err != nil {
		t.Fatal(err)
	}
	on := map[string]string{}
	for _, it := range listed.Items {
		if it.On {
			on[it.Name] = it.Source + ":" + strings.Join(it.Agents, ",")
		}
	}
	if len(on) != 1 || on["kit"] != "magpie:pi" {
		t.Errorf("list: %+v", listed.Items)
	}
	if out := must("plugin", "list", "."); !strings.Contains(out, "kit") {
		t.Errorf("list:\n%s", out)
	}

	must("plugin", "off", ".", "kit")
	if _, err := os.Lstat(filepath.Join(proj, ".agents/skills/tdd")); err == nil {
		t.Error("kit's skill stayed")
	}
}
