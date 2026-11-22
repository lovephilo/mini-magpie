package library

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
)

// OwnResource is something the project's own files already give an agent,
// that magpie didn't place (#7245, #7247): shown read-only, never changed
// or taken away. Credentials never go in it: a server's URL, arguments and
// environment stay in the project's file, only its transport is read.
type OwnResource struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Agent       string `json:"agent,omitempty"`
	Event       string `json:"event,omitempty"`
	Description string `json:"description,omitempty"`
	Transport   string `json:"transport,omitempty"`
}

// ownResources reads the skills, servers and Pi packages that the
// project has apart from what magpie wrote. A file it can't read or a
// link out of the folder is left out: unknown, never a wrong list.
func (p *Project) ownResources() map[string][]OwnResource {
	out := map[string][]OwnResource{}
	for _, rel := range projectSkillsDirs {
		out["skills"] = append(out["skills"], p.ownSkills(rel)...)
	}
	for id, pf := range projectMCPFiles {
		out["servers"] = append(out["servers"], p.ownServers(id, pf.rel, pf.format)...)
	}
	out["pi"] = p.ownPi()
	for k, rows := range out {
		if len(rows) == 0 {
			delete(out, k)
		}
	}
	return out
}

func (p *Project) ownSkills(rel string) []OwnResource {
	dir := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if p.inside(dir) != nil {
		return nil
	}
	var out []OwnResource
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		path := rel + "/" + e.Name()
		abs := filepath.Join(dir, e.Name())
		if slices.Contains(p.Placed, path) || ours(abs, e.Name()) || p.inside(abs) != nil {
			continue
		}
		if m, ok := readMeta(abs); ok {
			name := e.Name()
			if m.Name != "" {
				name = m.Name
			}
			out = append(out, OwnResource{Name: name, Path: path, Description: m.Description})
		}
	}
	return out
}

func (p *Project) ownServers(id, rel string, format mcpFormat) []OwnResource {
	abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if p.inside(abs) != nil || !exists(abs) {
		return nil
	}
	f := &mcpFile{Path: abs, Format: format}
	entries, err := f.entries()
	if err != nil {
		return nil
	}
	var out []OwnResource
	for name, entry := range entries {
		if slices.Contains(p.Wrote[rel], name) {
			continue
		}
		row := OwnResource{Name: name, Path: rel, Agent: id}
		if s, ok := f.decode(name, entry); ok {
			row.Transport = s.Transport
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ownPi are the packages the project's .pi/settings.json declares that magpie
// didn't write: its own, which can be adopted (#7249).
func (p *Project) ownPi() []OwnResource {
	abs := filepath.Join(p.Dir, filepath.FromSlash(piSettingsRel))
	if p.inside(abs) != nil {
		return nil
	}
	list, err := projectPiList(abs)
	if err != nil {
		return nil
	}
	var out []OwnResource
	for _, r := range list {
		pk, ok := piPackageOf(r)
		if !ok || slices.ContainsFunc(p.PiRecs, func(x PiRec) bool { return piIDOf(x.Source) == piIDOf(pk.Source) }) {
			continue
		}
		row := OwnResource{Name: pk.Source, Path: piSettingsRel, Agent: "pi"}
		if !pk.On {
			row.Event = "off"
		}
		if pk.Filtered {
			row.Description = "filtered"
		}
		out = append(out, row)
	}
	return out
}
