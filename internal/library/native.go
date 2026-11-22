package library

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// NativePart is one thing a native plugin or package declares.
type NativePart struct {
	// Kind is skill.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Detail is the skill's description.
	Detail string `json:"detail,omitempty"`

	dir string // a skill's folder, what a Pi package's filters match
}

// NativePlugin is a plugin or package an agent installed itself.
type NativePlugin struct {
	Agent     string `json:"agent"`
	AgentName string `json:"agentName"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	// Source is the entry naming the package in settings.json.
	Source string `json:"source,omitempty"`
	// Scope is user, or project for one a project's own settings name
	Scope   string `json:"scope"`
	Project string `json:"project,omitempty"`
	Dir     string `json:"dir"`
	// Enabled is what the agent's own settings say; nil when they don't
	Enabled *bool `json:"enabled,omitempty"`
	// Loaded is always "unknown": only a session shows what was loaded
	Loaded string       `json:"loaded"`
	Parts  []NativePart `json:"parts"`
}

const nativePartsMax = 500

// ReadNative lists the skills declared by installed Pi packages.
func ReadNative() []NativePlugin {
	out := piNativePlugins()
	if out == nil {
		out = []NativePlugin{}
	}
	return out
}

// nativeSkills are the skills below dir: a folder with a SKILL.md is one,
// not looked into further.
func nativeSkills(dir string, depth int) []NativePart {
	if m, ok := readMeta(dir); ok {
		name := m.Name
		if name == "" {
			name = filepath.Base(dir)
		}
		return []NativePart{{Kind: "skill", Name: name, Detail: m.Description, dir: dir}}
	}
	if depth > 6 {
		return nil
	}
	var out []NativePart
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue
		}
		d := filepath.Join(dir, e.Name())
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 && isDir(d) {
			out = append(out, nativeSkills(d, depth+1)...)
		}
		if len(out) >= nativePartsMax {
			break
		}
	}
	return out
}

// nativeUnique drops a part listed twice, and keeps the list bounded.
func nativeUnique(parts []NativePart) []NativePart {
	seen := map[NativePart]bool{}
	out := []NativePart{}
	for _, p := range parts {
		if seen[p] || len(out) >= nativePartsMax {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func piNativePlugins() []NativePlugin {
	var out []NativePlugin
	var local *piPlace
	for _, p := range piPlaces() {
		if local == nil {
			c := p
			local = &c
		}
		out = append(out, piNativeIn(p, p, "user", "")...)
	}
	if local != nil {
		for _, dir := range nativeProjects() {
			pp := *local
			pp.dir = filepath.Join(dir, ".pi")
			// a project's packages load once Pi trusts the project
			out = append(out, piNativeIn(*local, pp, "project", dir)...)
		}
	}
	return out
}

// nativeProjects are the library's projects, read without changing it.
func nativeProjects() []string {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range l.Projects {
		out = append(out, p.Dir)
	}
	return out
}

// piNativeIn lists the packages in the settings.json of where, for the Pi
// pi. One that isn't on disk yet is not listed: Pi installs it when it
// next starts, and nothing is known of what it declares.
func piNativeIn(pi, where piPlace, scope, project string) []NativePlugin {
	s, err := where.settings()
	if err != nil {
		return nil
	}
	var out []NativePlugin
	seen := map[string]bool{}
	for _, r := range s.pkgs {
		pk, ok := piPackageOf(r)
		if !ok {
			continue
		}
		id := where.piIdentity(pk.Source)
		if seen[id] {
			continue
		}
		seen[id] = true
		dir := where.packageDir(pk)
		if dir == "" {
			continue
		}
		var man struct {
			Name, Version string
		}
		if raw, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			json.Unmarshal(stripBOM(raw), &man)
		}
		p := NativePlugin{Agent: pi.a.ID, AgentName: pi.a.Name, Name: pk.Name, Version: man.Version, Source: pk.Source,
			Scope: scope, Project: project, Dir: dir, Loaded: "unknown", Parts: piSkills(dir)}
		if man.Name != "" {
			p.Name = man.Name
		}
		if scope == "user" {
			on := pk.On
			p.Enabled = &on
		}
		out = append(out, p)
	}
	return out
}

// piSkills are the skills a package declares: package.json pi.skills when
// it has a "pi" object, else its skills folder.
func piSkills(root string) []NativePart {
	var pkg struct {
		Pi map[string]json.RawMessage `json:"pi"`
	}
	if raw, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
		json.Unmarshal(stripBOM(raw), &pkg)
	}
	if pkg.Pi == nil {
		return nativeUnique(nativeSkills(filepath.Join(root, "skills"), 0))
	}
	var entries []string
	if json.Unmarshal(pkg.Pi["skills"], &entries) != nil {
		return []NativePart{}
	}
	var dirs, drops []string
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e, "!") || strings.HasPrefix(e, "-"):
			drops = append(drops, e[1:])
		case strings.HasPrefix(e, "+"):
		case piIsPattern(e):
			dirs = append(dirs, piExpand(root, e)...)
		default:
			if d, ok := inside(root, e); ok {
				dirs = append(dirs, d)
			}
		}
	}
	var parts []NativePart
	dropped := func(p string) bool {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return true
		}
		rel = filepath.ToSlash(rel)
		for _, x := range drops {
			x = strings.TrimPrefix(filepath.ToSlash(x), "./")
			re := piGlob(x)
			if rel == x || re.MatchString(rel) || re.MatchString(rel+"/SKILL.md") || re.MatchString(filepath.Base(p)) {
				return true
			}
		}
		return false
	}
	for _, d := range dirs {
		if dropped(d) {
			continue
		}
		if isDir(d) {
			for _, sk := range nativeSkills(d, 0) {
				if !dropped(sk.dir) {
					parts = append(parts, sk)
				}
			}
		} else if strings.HasSuffix(d, ".md") {
			if b, err := os.ReadFile(d); err == nil {
				m := parseMeta(b)
				name := m.Name
				if name == "" {
					name = strings.TrimSuffix(filepath.Base(d), ".md")
				}
				parts = append(parts, NativePart{Kind: "skill", Name: name, Detail: m.Description, dir: d})
			}
		}
	}
	return nativeUnique(parts)
}

// piExpand is the folders and files below root that a glob of a package's
// manifest matches.
func piExpand(root, glob string) []string {
	re := piGlob(strings.TrimPrefix(filepath.ToSlash(glob), "./"))
	var out []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == "." {
			return nil
		}
		if re.MatchString(filepath.ToSlash(rel)) {
			out = append(out, p)
		}
		if len(out) >= nativePartsMax {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}
