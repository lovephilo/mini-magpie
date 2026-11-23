package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/edit"
)

// A project can be given instructions of its own (VictorHong1022 on X), so
// the user-wide ones keep only what holds everywhere: written into the
// file each picked agent reads a project's instructions from, between the
// same two marker lines the user-wide part has (instructions.go). The rest
// of the file is the user's and is never touched; turned off, the part
// comes out, and a file magpie made goes once nothing is left in it.
//
// Pi reads the first of these files that exists. A new file uses AGENTS.md.
var piProjectInstructions = []string{"AGENTS.override.md", "AGENTS.md", "AGENTS.MD", "CLAUDE.md", "CLAUDE.MD"}

// ProjectInstrFile is the default project instructions file for the agent.
func ProjectInstrFile(agentID string) string {
	if agentID == "pi" {
		return "AGENTS.md"
	}
	return ""
}

func projectInstrRel(dir string) string {
	for _, name := range piProjectInstructions {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && !fi.IsDir() {
			return name
		}
	}
	return ProjectInstrFile("pi")
}

// InstrFile is a project file magpie wrote the project's instructions
// into: the hash of the part as written, and whether magpie made the file.
type InstrFile struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Made bool   `json:"made,omitempty"`
}

// syncProjectInstr writes the project's instructions into the file of
// each agent picked for them, and takes them out of a file no longer
// wanted. A part the user edited in the file is left alone until the
// project's text changes; one taken out of the file is written again.
func (l *Library) syncProjectInstr(p *Project, fail func(what string, err error)) {
	text := markersOut(projectInstrText(p.Instr))
	wanted := map[string]bool{}
	if text != "" && slices.Contains(p.InstrAgents, "pi") {
		wanted[projectInstrRel(p.Dir)] = true
	}
	rec := map[string]InstrFile{}
	for _, f := range p.InstrFiles {
		rec[f.Path] = f
	}
	var globals map[string]bool // the agents' user-wide files, found once
	var kept []InstrFile
	// what's no longer wanted: magpie's part out, and a file it made away
	// once nothing of the user's is in it
	for _, f := range p.InstrFiles {
		if !slices.Contains(piProjectInstructions, f.Path) {
			kept = append(kept, f)
			continue // only Pi's project instructions are still managed
		}
		if wanted[f.Path] {
			continue
		}
		abs := filepath.Join(p.Dir, filepath.FromSlash(f.Path))
		if err := p.inside(abs); err != nil {
			fail("instructions", err)
			kept = append(kept, f)
			continue
		}
		raw, err := os.ReadFile(abs)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			fail("instructions", err)
			kept = append(kept, f)
			continue
		}
		file := string(raw)
		if _, _, _, ok := split(file); !ok {
			continue // the user took it out themselves
		}
		rest := own(strings.ReplaceAll(file, "\r\n", "\n"))
		if rest == "" && f.Made {
			err = os.Remove(abs)
		} else {
			err = edit.WriteAtomic(abs, []byte(withEnds(withBlock(file, ""), file)))
		}
		if err != nil {
			fail("instructions", err)
			kept = append(kept, f)
		}
	}
	for _, rel := range slices.Sorted(func(yield func(string) bool) {
		for r := range wanted {
			if !yield(r) {
				return
			}
		}
	}) {
		abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
		r, had := rec[rel]
		if globals == nil {
			globals = l.globalInstrFiles()
		}
		if err := p.inside(abs); err != nil {
			fail("instructions", err)
			if had {
				kept = append(kept, r)
			}
			continue
		}
		if globals[realBelow(abs)] {
			fail("instructions", fmt.Errorf("%s is an agent's user-wide instructions file, which magpie writes from the shared instructions: it's left as it is", rel))
			if had {
				kept = append(kept, r)
			}
			continue
		}
		raw, err := os.ReadFile(abs)
		made := r.Made
		switch {
		case errors.Is(err, os.ErrNotExist):
			made = !had || r.Made
		case err != nil:
			fail("instructions", err)
			if had {
				kept = append(kept, r)
			}
			continue
		}
		file := string(raw)
		_, have, _, ok := split(file)
		switch {
		case ok && have == text:
			kept = append(kept, InstrFile{Path: rel, Hash: hash(text), Made: made})
			continue
		case ok && had && hash(have) != r.Hash && hash(text) == r.Hash:
			// edited in the file since, and the project's text hasn't
			// changed: the user's edit stays until it does
			kept = append(kept, r)
			continue
		}
		if raw == nil {
			if err := p.mkdirs(filepath.Dir(abs)); err != nil {
				fail("instructions", err)
				continue
			}
		}
		if err := edit.WriteAtomic(abs, []byte(withEnds(withBlock(file, text), file))); err != nil {
			fail("instructions", err)
			if had {
				kept = append(kept, r)
			}
			continue
		}
		kept = append(kept, InstrFile{Path: rel, Hash: hash(text), Made: made})
	}
	slices.SortFunc(kept, func(x, y InstrFile) int { return strings.Compare(x.Path, y.Path) })
	p.InstrFiles = kept
}

// withEnds gives next the line ends the file it was made from has: a
// file of the user's written with CRLF keeps them.
func withEnds(next, file string) string {
	if strings.Contains(file, "\r\n") {
		return strings.ReplaceAll(next, "\n", "\r\n")
	}
	return next
}

// globalInstrFiles are, links followed, the agents' user-wide
// instructions files and the file the shared set is kept in: a project
// file that is one of them (a project at the home folder, or a file
// linked to one) would have the project's part and the shared one fight
// over the same lines, so it is left alone.
func (l *Library) globalInstrFiles() map[string]bool {
	out := map[string]bool{realBelow(l.sharedPath()): true}
	for _, t := range everyTarget() {
		if t.Instructions != "" {
			out[realBelow(t.Instructions)] = true
		}
	}
	return out
}

// ProjectInstr is a change to a project's instructions: its text, the
// agents it is written for, or both; nil leaves that as it is.
type ProjectInstr struct {
	Text   *string
	Agents *[]string
}

// ProjectInstructions sets a project's own instructions, and the agents
// whose project file they are written into; no agents, or no text, takes
// them out of the project's files.
func ProjectInstructions(dir string, c ProjectInstr) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if c.Agents != nil {
			var ids []string
			for _, id := range *c.Agents {
				if ProjectInstrFile(id) == "" {
					return fmt.Errorf("magpie knows of no file %s reads a project's instructions from", id)
				}
				ids = set(ids, id, true)
			}
			p.InstrAgents = ids
		}
		if c.Text != nil {
			p.Instr = projectInstrText(*c.Text)
		}
		return nil
	})
}

func projectInstrText(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}
