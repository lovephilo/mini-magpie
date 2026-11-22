package library

import (
	"errors"
	"fmt"
	"slices"
)

// withPlugins adds the skills and servers of enabled Library plugins for this sync.
func (l *Library) withPlugins(p *Project) (skills, servers map[string][]string) {
	if len(p.Plugins) == 0 {
		return p.Skills, p.Servers
	}
	clone := func(m map[string][]string) map[string][]string {
		out := make(map[string][]string, len(m))
		for k, v := range m {
			out[k] = slices.Clone(v)
		}
		return out
	}
	skills, servers = clone(p.Skills), clone(p.Servers)
	add := func(m map[string][]string, name string, agents []string, takes func(string) bool) {
		for _, a := range agents {
			if takes(a) {
				m[name] = set(m[name], a, true)
			}
		}
	}
	for name, agents := range p.Plugins {
		b := l.plugin(name)
		if b == nil || b.Off {
			continue
		}
		for _, n := range b.Skills {
			if s := l.skill(n); s != nil && s.Bundle == b.Name {
				add(skills, n, agents, func(a string) bool { return ProjectSkillsDir(a) != "" })
			}
		}
		for _, n := range b.MCP {
			if s := l.server(n); s != nil && s.Bundle == b.Name {
				add(servers, n, agents, func(a string) bool { return ProjectMCPFile(a) != "" })
			}
		}
	}
	return skills, servers
}

// ProjectPlugin sets which agents get a library plugin in a project: each
// of its parts goes to those of them that take it there. None takes the
// plugin out of the project, and with it only what magpie wrote for it.
func ProjectPlugin(dir, name string, agents []string) (*Result, error) {
	for _, a := range agents {
		if err := checkAgent(a); err != nil {
			return nil, err
		}
	}
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if name == "" {
			return errors.New("no plugin given")
		}
		var ids []string
		for _, id := range agents {
			if !projectPluginAgent(id) {
				return fmt.Errorf("magpie knows of nowhere %s reads a project's skills or servers from", id)
			}
			ids = set(ids, id, true)
		}
		if len(ids) == 0 {
			delete(p.Plugins, name)
			if len(p.Plugins) == 0 {
				p.Plugins = nil
			}
			return nil
		}
		b := l.plugin(name)
		if b == nil {
			return fmt.Errorf("no plugin called %s", name)
		}
		if err := b.checkProjectParts(); err != nil {
			return err
		}
		if p.Plugins == nil {
			p.Plugins = map[string][]string{}
		}
		p.Plugins[name] = ids
		return nil
	})
}

func projectPluginAgent(id string) bool {
	return ProjectSkillsDir(id) != "" || ProjectMCPFile(id) != ""
}

func (b *Plugin) checkProjectParts() error {
	if len(b.Hooks)+len(b.Subagents) > 0 && len(b.Skills)+len(b.MCP) == 0 && !piManifest(pluginDir(b.Name)) {
		return fmt.Errorf("%s has only hooks or subagents, which magpie can't apply to a project", b.Name)
	}
	return nil
}

// ProjectHooks clears the named project hook selections when agents is empty.
func ProjectHooks(dir string, names, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if len(names) == 0 {
			return errors.New("no hooks given")
		}
		for _, n := range names {
			if l.hook(n) == nil {
				return fmt.Errorf("no hook called %s", n)
			}
		}
		if len(agents) > 0 {
			return fmt.Errorf("magpie knows of no file %s reads a project's hooks from", agents[0])
		}
		for _, n := range names {
			delete(p.Hooks, n)
		}
		if len(p.Hooks) == 0 {
			p.Hooks = nil
		}
		return nil
	})
}

// dropProjectHooks takes hooks leaving the library out of every project.
func (l *Library) dropProjectHooks(names []string) {
	for _, p := range l.Projects {
		for _, n := range names {
			delete(p.Hooks, n)
		}
		if len(p.Hooks) == 0 {
			p.Hooks = nil
		}
	}
}

// dropProjectPlugin takes a plugin out of every project, and their
// worktrees: it is leaving the library.
func (l *Library) dropProjectPlugin(name string) {
	for _, p := range l.Projects {
		delete(p.Plugins, name)
		if len(p.Plugins) == 0 {
			p.Plugins = nil
		}
	}
}
