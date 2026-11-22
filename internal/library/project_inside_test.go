package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func symlinkAt(t *testing.T, to, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Skip("no symlinks here:", err)
	}
}

func problemAbout(r *Result, what string) bool {
	for _, p := range r.Problems {
		if strings.HasPrefix(p.What, what) {
			return true
		}
	}
	return false
}

// A repository can include links to files outside it. Pi's project
// instructions leave both existing and dangling external links alone.
func TestProjectInstructionsStayInTheProject(t *testing.T) {
	h, dir := instrProject(t)
	file := filepath.Join(dir, "AGENTS.md")
	rc := filepath.Join(h, ".zshrc")
	write(t, rc, "export A=1\n")
	symlinkAt(t, rc, file)
	text := "Run `make` first."
	r, err := ProjectInstructions(dir, ProjectInstr{Text: &text, Agents: &[]string{"pi"}})
	if err != nil {
		t.Fatal(err)
	}
	if !problemAbout(r, "project:instructions") {
		t.Errorf("problems: %+v", r.Problems)
	}
	if got := read(t, rc); got != "export A=1\n" {
		t.Errorf("~/.zshrc = %q", got)
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	nothing := filepath.Join(h, "made-by-magpie")
	symlinkAt(t, nothing, file)
	r, err = Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !problemAbout(r, "project:instructions") {
		t.Errorf("dangling link problems: %+v", r.Problems)
	}
	gone(t, nothing)
}

// A project instructions file can link to another file in the project.
func TestProjectInstructionsThroughALinkInside(t *testing.T) {
	_, dir := instrProject(t)
	target := filepath.Join("docs", "AGENTS.md")
	file := filepath.Join(dir, "AGENTS.md")
	write(t, filepath.Join(dir, target), "Mine.\n")
	symlinkAt(t, target, file)
	setInstr(t, dir, "Here.", "pi")
	if got := read(t, filepath.Join(dir, target)); got != "Mine.\n\n"+block("Here.")+"\n" {
		t.Errorf("docs/AGENTS.md = %q", got)
	}
	if !isLink(t, file) {
		t.Error("AGENTS.md no longer links to docs/AGENTS.md")
	}
}

// A link to a shared folder outside the project receives no skills.
func TestProjectSkillsStayInTheProject(t *testing.T) {
	_, proj := projectLib(t)
	out := t.TempDir()
	symlinkAt(t, out, filepath.Join(proj, ".agents"))
	r, err := ProjectSkill(proj, "pdf", []string{"pi"})
	if err != nil {
		t.Fatal(err)
	}
	if !problemAbout(r, "project:pdf") {
		t.Errorf("problems: %+v", r.Problems)
	}
	es, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 0 {
		t.Errorf("%s has %v", out, es)
	}
}

// A project's MCP file that leads out of it gets none of the servers
// (and none of their keys).
func TestProjectServersStayInTheProject(t *testing.T) {
	h, proj := mcpProject(t)
	out := filepath.Join(h, "public.json")
	write(t, out, "{}\n")
	mcp := filepath.Join(proj, ".pi", "mcp.json")
	if err := os.Remove(mcp); err != nil {
		t.Fatal(err)
	}
	symlinkAt(t, out, mcp)
	r, err := ProjectServer(proj, "fs", []string{"pi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) == 0 {
		t.Error("no problem said")
	}
	if got := read(t, out); got != "{}\n" {
		t.Errorf("%s = %q", out, got)
	}
}
