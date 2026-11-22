package library

import (
	"errors"
	"fmt"
)

// ProjectSubagents clears the named project subagent selections when agents is empty.
func ProjectSubagents(dir string, names, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if len(names) == 0 {
			return errors.New("no subagents given")
		}
		for _, n := range names {
			if l.subagent(n) == nil {
				return fmt.Errorf("no subagent called %s", n)
			}
		}
		if len(agents) > 0 {
			return fmt.Errorf("magpie knows of no folder %s reads a project's subagents from", agents[0])
		}
		for _, n := range names {
			delete(p.Subagents, n)
		}
		return nil
	})
}

// renameProjectSubagents has the projects give a subagent its new name.
func (l *Library) renameProjectSubagents(old, name string) {
	for _, p := range l.Projects {
		if a, ok := p.Subagents[old]; ok {
			delete(p.Subagents, old)
			p.Subagents[name] = a
		}
	}
}
