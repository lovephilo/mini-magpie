package library

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// claudeLocal is the ownership record saved by the former Claude Code project adapter.
type claudeLocal struct {
	Root    string   `json:"root"`
	Servers []string `json:"servers,omitempty"`
	Off     []string `json:"off,omitempty"`
}

// projectByKey is the project the router knows by key.
func (l *Library) projectByKey(key string) *Project {
	for _, p := range l.Projects {
		if projectKey(p.Dir) == key {
			return p
		}
	}
	return nil
}

// dropMadeFile takes away a file magpie made once nothing is left in it;
// one with anything of the user's in it is theirs from then on.
func (p *Project) dropMadeFile(rel string) {
	i := slices.Index(p.MadeFiles, rel)
	if i < 0 {
		return
	}
	abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if p.inside(abs) != nil {
		return
	}
	if blankFile(abs) {
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			return
		}
	}
	p.MadeFiles = slices.Delete(p.MadeFiles, i, i+1)
}

// ---- worktrees -------------------------------------------------------------

// syncTrees gives the project's folder in each other worktree of its
// repository the project's set, as its own project magpie keeps records
// of (Project.Trees), and takes it back out of a folder that is no longer
// one of them. A worktree gone from disk takes its records with it:
// nothing of magpie's is left there to take back.
func (l *Library) syncTrees(p *Project, res *Result) {
	dirs := p.treeDirs()
	var trees []*Project
	for _, d := range dirs {
		t := p.tree(d)
		if t == nil {
			t = &Project{Dir: d}
		}
		t.Copy, t.Skills, t.Servers, t.ServersOff, t.SkillsOff, t.Subagents = p.Copy, p.Skills, p.Servers, p.ServersOff, p.SkillsOff, p.Subagents
		t.Instr, t.InstrAgents, t.Plugins, t.Hooks, t.Pi = p.Instr, p.InstrAgents, p.Plugins, p.Hooks, p.Pi
		l.syncFolder(t, res)
		trees = append(trees, t)
	}
	for _, t := range p.Trees {
		if slices.ContainsFunc(trees, func(x *Project) bool { return x.Dir == t.Dir }) {
			continue
		}
		if fi, err := os.Stat(t.Dir); err != nil || !fi.IsDir() {
			continue
		}
		// no longer one of the repository's worktrees, or no longer the
		// project's: what magpie put there comes out
		t.Skills, t.Servers, t.ServersOff, t.SkillsOff, t.Subagents = nil, nil, nil, nil, nil
		t.Instr, t.InstrAgents, t.Plugins, t.Hooks, t.Pi = "", nil, nil, nil, nil
		l.syncFolder(t, res)
		if t.holds() {
			trees = append(trees, t)
		}
	}
	for _, t := range trees {
		t.Trees = nil
	}
	p.Trees = trees
}

func (p *Project) tree(dir string) *Project {
	for _, t := range p.Trees {
		if t.Dir == dir {
			return t
		}
	}
	return nil
}

// holds reports whether the folder still has entries managed for Pi.
func (p *Project) holds() bool {
	return slices.ContainsFunc(p.Placed, piProjectSkillEntry) ||
		slices.ContainsFunc(p.InstrFiles, func(f InstrFile) bool { return slices.Contains(piProjectInstructions, f.Path) }) ||
		len(p.Wrote[ProjectMCPFile("pi")]) > 0 || len(p.PiRecs) > 0 ||
		slices.Contains(p.MadeFiles, ProjectMCPFile("pi")) || slices.Contains(p.MadeFiles, piSettingsRel)
}

// ignored are the files and folders of the project magpie put there, which
// are kept out of git.
func (p *Project) ignored() []string {
	out := slices.Concat(p.Placed, p.MadeFiles)
	for _, f := range p.AgentFiles {
		out = append(out, f.Path)
	}
	// a file magpie made for the project's instructions; one of the
	// user's, in git or not, stays as git has it
	for _, f := range p.InstrFiles {
		if f.Made {
			out = append(out, f.Path)
		}
	}
	return out
}

// treesChanged says whether a project's repository has a worktree its
// records don't, or lost one: the library is synced again then
// (keepProjectTrees), for a worktree made with git to follow its project.
func (l *Library) treesChanged() bool {
	for _, p := range l.Projects {
		// a folder made a repository since (git init): its entries go
		// into the new info/exclude
		if len(p.ignored()) > 0 {
			if g, ok := gitOf(p.Dir); ok {
				b, _ := os.ReadFile(filepath.Join(g.Common, "info", "exclude"))
				if !strings.Contains(string(b), excludeBegin(p.Dir)) {
					return true
				}
			}
		}
		if len(p.Skills)+len(p.Servers)+len(p.ServersOff)+len(p.SkillsOff)+len(p.Subagents)+len(p.InstrAgents)+len(p.Plugins)+len(p.Hooks)+len(p.Pi) == 0 && len(p.Trees) == 0 {
			continue
		}
		dirs := p.treeDirs()
		if len(dirs) != len(p.Trees) {
			return true
		}
		for _, d := range dirs {
			if p.tree(d) == nil {
				return true
			}
		}
	}
	return false
}

// keepProjectTrees syncs the library again when a project's repository
// has a new worktree, or lost one, or the project's folder became a
// repository.
func keepProjectTrees() {
	mu.Lock()
	l, err := load()
	mu.Unlock()
	if err != nil || !l.treesChanged() {
		return
	}
	if _, err := change(func(*Library) error { return nil }); err != nil {
		log.Println("library: a project's worktrees:", err)
	}
}

// ---- changing -------------------------------------------------------------

// ProjectServerOff sets which agents have a global server turned off in a
// project; none gives it back to the project as the global set has it.
func ProjectServerOff(dir, name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if l.server(name) == nil {
			return fmt.Errorf("no server called %s", name)
		}
		if len(agents) > 0 {
			return fmt.Errorf("magpie can't turn a server off in one project for %s", agents[0])
		}
		delete(p.ServersOff, name)
		return nil
	})
}

// ProjectSkillsOff sets which agents have each of some global skills
// turned off in a project; none gives them back.
func ProjectSkillsOff(dir string, names, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if len(names) == 0 {
			return fmt.Errorf("no skills given")
		}
		for _, name := range names {
			if l.skill(name) == nil {
				return fmt.Errorf("no skill called %s", name)
			}
		}
		if len(agents) > 0 {
			return fmt.Errorf("magpie can't turn a skill off in one project for %s", agents[0])
		}
		for _, name := range names {
			delete(p.SkillsOff, name)
		}
		return nil
	})
}
