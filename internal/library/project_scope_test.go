package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Pi's project skills and MCP servers follow Git worktrees.
func TestProjectWorktreeFollows(t *testing.T) {
	sandbox(t)
	proj := filepath.Join(t.TempDir(), "shop")
	write(t, filepath.Join(proj, ".gitignore"), "node_modules/\n")
	gitInit(t, proj)
	ok(t)(AddProject(proj))
	ok(t)(SaveServer("", Server{Name: "erp", Transport: "http", URL: "https://example.com/mcp"}))
	src := filepath.Join(t.TempDir(), "src")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(src, []string{"pdf"}, nil))
	ok(t)(ProjectSkill(proj, "pdf", []string{"pi"}))
	ok(t)(ProjectServer(proj, "erp", []string{"pi"}))

	// git worktree add ../shop-wt
	wt := filepath.Join(filepath.Dir(proj), "shop-wt")
	own := filepath.Join(proj, ".git", "worktrees", "shop-wt")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+own+"\n")
	write(t, filepath.Join(own, "gitdir"), filepath.Join(wt, ".git")+"\n")
	write(t, filepath.Join(own, "commondir"), "../..\n")
	l, _ := load()
	if !l.treesChanged() {
		t.Fatal("a new worktree isn't noticed")
	}
	keepProjectTrees()
	if p := filepath.Join(wt, ".agents", "skills", "pdf"); !isLink(t, p) {
		t.Errorf("the worktree hasn't the project's skill")
	}
	if s := servers(t, filepath.Join(wt, ".pi", "mcp.json"), "mcpServers"); s["erp"] == nil {
		t.Errorf("the worktree hasn't the project's server: %v", s)
	}
	if g := excluded(t, proj); strings.Count(g, "/.agents/skills/pdf\n") != 1 || !strings.Contains(g, "/.pi/mcp.json\n") {
		t.Errorf("info/exclude:\n%s", g)
	}
	v, _ := Read(nil)
	if !slices.Equal(v.Projects[0].Trees, []string{wt}) {
		t.Errorf("trees: %v", v.Projects[0].Trees)
	}
	if l, _ = load(); l.treesChanged() {
		t.Error("synced again with nothing changed")
	}

	// a change to the project reaches the worktree
	ok(t)(ProjectSkill(proj, "pdf", nil))
	gone(t, filepath.Join(wt, ".agents", "skills", "pdf"))

	// git worktree remove: magpie lets it go
	os.RemoveAll(wt)
	os.RemoveAll(own)
	if l, _ = load(); !l.treesChanged() {
		t.Fatal("a worktree removed isn't noticed")
	}
	keepProjectTrees()
	if v, _ := Read(nil); len(v.Projects[0].Trees) != 0 {
		t.Errorf("trees after: %v", v.Projects[0].Trees)
	}
}
