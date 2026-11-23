package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/tidwall/jsonc"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// projectMCPFiles gives Pi its native MCP file in each project.
var projectMCPFiles = map[string]struct {
	rel    string
	format mcpFormat
}{
	"pi": {".pi/mcp.json", fmtPiNative},
}

// ProjectMCPFile is the file, in a project, an agent reads the project's
// MCP servers from: "" for one magpie can't give a project's servers to.
func ProjectMCPFile(agent string) string { return projectMCPFiles[agent].rel }

// ProjectNoSSE says whether an agent's project file can't take a server
// over SSE, whatever its user-wide one can.
func ProjectNoSSE(agent string) bool {
	f, ok := projectMCPFiles[agent]
	return ok && errors.Is((&mcpFile{Format: f.format}).supports(&Server{Transport: "sse"}), errNoSSE)
}

// syncProjectMCP writes the library's servers the project has into each
// agent's file there, and takes out those magpie wrote that it no longer
// has; an entry by the same name that magpie didn't write is left as it
// is, and so is everything else in the file.
func (l *Library) syncProjectMCP(p *Project, fail func(what string, err error)) {
	want := map[string][]*Server{} // the file → its servers
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for n := range p.Servers {
			if !yield(n) {
				return
			}
		}
	}) {
		// one turned off (ServerOn) is off in every project too, and
		// keeps the project's agents for when it is on again
		s := l.server(name)
		if s == nil || s.Hidden {
			continue
		}
		for _, id := range p.Servers[name] {
			pf, ok := projectMCPFiles[id]
			if !ok {
				continue
			}
			rel := pf.rel
			if err := (&mcpFile{Format: pf.format}).supports(s); err != nil {
				if errors.Is(err, errNoSSE) {
					err = fmt.Errorf("%s can't reach a server over SSE", rel)
				}
				fail("mcp:"+name, err)
				continue
			}
			if !slices.ContainsFunc(want[rel], func(x *Server) bool { return x.Name == s.Name }) {
				want[rel] = append(want[rel], through(s, gateway.URL()))
			}
		}
	}
	files := map[string]mcpFormat{}
	for _, pf := range projectMCPFiles {
		if len(want[pf.rel]) > 0 || len(p.Wrote[pf.rel]) > 0 {
			files[pf.rel] = pf.format
		}
	}
	wrote := maps.Clone(p.Wrote)
	if wrote == nil {
		wrote = map[string][]string{}
	}
	for _, rel := range slices.Sorted(func(yield func(string) bool) {
		for r := range files {
			if !yield(r) {
				return
			}
		}
	}) {
		abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
		f := &mcpFile{Path: abs, Format: files[rel]}
		had := p.Wrote[rel]
		err := p.inside(abs)
		var entries map[string]map[string]any
		if err == nil {
			entries, err = f.entries()
		}
		if err != nil {
			fail("", err)
			continue
		}
		var mine []string
		for _, name := range had {
			if slices.ContainsFunc(want[rel], func(s *Server) bool { return s.Name == name }) {
				continue
			}
			if entries[name] == nil {
				continue // taken out by hand: forgotten
			}
			if err := f.del(name); err != nil {
				fail("mcp:"+name, err)
				mine = append(mine, name)
			}
		}
		for _, s := range want[rel] {
			s := f.withCmdVars(s)
			old := entries[s.Name]
			if old != nil && !slices.Contains(had, s.Name) {
				fail("mcp:"+s.Name, fmt.Errorf("%s has a server called %s already that isn't magpie's: it's left as it is", rel, s.Name))
				continue
			}
			if old != nil {
				if cur, ok := f.current(s.Name, old, s); ok && cur.same(s) && !f.behind(s, old) {
					mine = append(mine, s.Name)
					continue
				}
			}
			if !exists(abs) {
				if err := p.mkdirs(filepath.Dir(abs)); err != nil {
					fail("mcp:"+s.Name, err)
					continue
				}
				if !slices.Contains(p.MadeFiles, rel) {
					p.MadeFiles = append(p.MadeFiles, rel)
				}
			}
			if err := f.put(s, old); err != nil {
				fail("mcp:"+s.Name, err)
				if old != nil {
					mine = append(mine, s.Name)
				}
				continue
			}
			mine = append(mine, s.Name)
		}
		sort.Strings(mine)
		if len(mine) > 0 {
			wrote[rel] = mine
			continue
		}
		delete(wrote, rel)
		// a file magpie made goes once nothing is left in it; one with
		// anything of the user's in it is the user's from then on
		if i := slices.Index(p.MadeFiles, rel); i >= 0 {
			if blankFile(abs) {
				if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
					fail("", err)
					continue
				}
			}
			p.MadeFiles = slices.Delete(p.MadeFiles, i, i+1)
		}
	}
	if len(wrote) == 0 {
		wrote = nil
	}
	p.Wrote = wrote
	sort.Strings(p.MadeFiles)
}

// blankFile says whether a config file holds nothing but empty objects.
func blankFile(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	var doc map[string]any
	err = json.Unmarshal(jsonc.ToJSON(raw), &doc)
	return err == nil && blankMap(doc)
}

func blankMap(m map[string]any) bool {
	for _, v := range m {
		sub, ok := v.(map[string]any)
		if !ok || !blankMap(sub) {
			return false
		}
	}
	return true
}

// ProjectServer sets which agents get a library server in a project; none
// takes it out of the project.
func ProjectServer(dir, name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		if l.server(name) == nil {
			return fmt.Errorf("no server called %s", name)
		}
		var ids []string
		for _, id := range agents {
			if ProjectMCPFile(id) == "" {
				return fmt.Errorf("magpie knows of no file %s reads a project's MCP servers from", id)
			}
			ids = set(ids, id, true)
		}
		if len(ids) == 0 {
			delete(p.Servers, name)
			return nil
		}
		if p.Servers == nil {
			p.Servers = map[string][]string{}
		}
		p.Servers[name] = ids
		return nil
	})
}

// renameProjectServers has the projects give a server its new name.
func (l *Library) renameProjectServers(old, name string) {
	for _, p := range l.Projects {
		if a, ok := p.Servers[old]; ok {
			delete(p.Servers, old)
			p.Servers[name] = a
		}
	}
}
