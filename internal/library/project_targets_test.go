package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Pi reads a project's shared skills folder and its own MCP file.
func TestProjectSkillsPi(t *testing.T) {
	_, proj := projectLib(t)
	if err := os.MkdirAll(filepath.Join(proj, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	ok(t)(ProjectSkill(proj, "pdf", []string{"pi"}))
	p := filepath.Join(proj, ".agents/skills/pdf")
	if !ours(p, "pdf") {
		t.Errorf("%s is not the Library skill", p)
	}
	if g := excluded(t, proj); !strings.Contains(g, "/.agents/skills/pdf\n") {
		t.Errorf("info/exclude lacks /.agents/skills/pdf:\n%s", g)
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(v.Agents, func(a AgentView) bool { return a.ID == "pi" })
	if i < 0 {
		t.Fatal("Pi is missing from the Library")
	}
	if row := v.Agents[i]; row.ProjectSkills != ".agents/skills" || row.ProjectMCP != ".pi/mcp.json" {
		t.Errorf("Pi project row: %+v", row)
	}
}
