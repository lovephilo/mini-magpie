package library

import (
	"path/filepath"
	"strings"
	"testing"
)

func nativeOf(t *testing.T, v []NativePlugin, agent, name string) NativePlugin {
	t.Helper()
	var got []NativePlugin
	for _, p := range v {
		if p.Agent == agent && p.Name == name {
			got = append(got, p)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one %s %s, got %d in %+v", agent, name, len(got), v)
	}
	return got[0]
}

func partsOf(p NativePlugin, kind string) []NativePart {
	var out []NativePart
	for _, x := range p.Parts {
		if x.Kind == kind {
			out = append(out, x)
		}
	}
	return out
}

// A Pi package is listed with the skills its package.json "pi" manifest
// names (and those a "!" entry drops), one with no manifest by its
// skills/ folder; a package Pi hasn't installed yet is not listed.
func TestNativePiPackages(t *testing.T) {
	here, _ := piTwo(t)
	nm := filepath.Join(here, "npm", "node_modules")
	write(t, filepath.Join(here, "settings.json"), `{"packages": ["npm:@acme/pi-kit", "npm:plain-skills", "npm:not-installed", {"source": "npm:off-pkg", "extensions": [], "skills": [], "prompts": [], "themes": []}]}`)
	write(t, filepath.Join(nm, "@acme", "pi-kit", "package.json"), `{"name": "@acme/pi-kit", "version": "1.2.0", "keywords": ["pi-package"], "pi": {"extensions": ["./ext"], "skills": ["./skills", "!**/draft"]}}`)
	write(t, filepath.Join(nm, "@acme", "pi-kit", "skills", "review", "SKILL.md"), "---\nname: review\ndescription: Review code\n---\n")
	write(t, filepath.Join(nm, "@acme", "pi-kit", "skills", "draft", "SKILL.md"), "---\nname: draft\n---\n")
	write(t, filepath.Join(nm, "@acme", "pi-kit", "ext", "index.ts"), "export default () => {}\n")
	write(t, filepath.Join(nm, "plain-skills", "package.json"), `{"name": "plain-skills", "version": "0.3.1"}`)
	write(t, filepath.Join(nm, "plain-skills", "skills", "tidy", "SKILL.md"), "---\nname: tidy\n---\n")
	write(t, filepath.Join(nm, "off-pkg", "package.json"), `{"name": "off-pkg"}`)

	v := ReadNative()
	var pis []NativePlugin
	for _, p := range v {
		if strings.HasPrefix(p.Agent, "pi") {
			pis = append(pis, p)
		}
	}
	if len(pis) != 3 {
		t.Fatalf("want the three installed packages, got %+v", pis)
	}
	kit := nativeOf(t, v, pis[0].Agent, "@acme/pi-kit")
	if kit.Version != "1.2.0" || kit.Scope != "user" || kit.Loaded != "unknown" || kit.Source != "npm:@acme/pi-kit" {
		t.Errorf("kit: %+v", kit)
	}
	if s := partsOf(kit, "skill"); len(s) != 1 || s[0].Name != "review" || s[0].Detail != "Review code" {
		t.Errorf("kit skills (the \"pi\" manifest, \"!**/draft\" drops one): %+v", s)
	}
	if s := partsOf(nativeOf(t, v, pis[0].Agent, "plain-skills"), "skill"); len(s) != 1 || s[0].Name != "tidy" {
		t.Errorf("a package with no manifest keeps its skills/: %+v", s)
	}
	if off := nativeOf(t, v, pis[0].Agent, "off-pkg"); off.Enabled == nil || *off.Enabled {
		t.Errorf("a package with every filter empty is off: %+v", off.Enabled)
	}
}

// A project's own .pi/settings.json packages are listed under it, as
// project scope.
func TestNativePiProjectPackages(t *testing.T) {
	here, _ := piTwo(t)
	_ = here
	proj := t.TempDir()
	if _, err := AddProject(proj); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, ".pi", "settings.json"), `{"packages": ["npm:proj-kit"]}`)
	write(t, filepath.Join(proj, ".pi", "npm", "node_modules", "proj-kit", "package.json"), `{"name": "proj-kit", "version": "2.0.0"}`)
	write(t, filepath.Join(proj, ".pi", "npm", "node_modules", "proj-kit", "skills", "p", "SKILL.md"), "---\nname: p\n---\n")
	var got *NativePlugin
	for _, p := range ReadNative() {
		if p.Name == "proj-kit" {
			p := p
			got = &p
		}
	}
	if got == nil {
		t.Fatalf("project package not listed")
	}
	if got.Scope != "project" || got.Project != proj || got.Enabled != nil || len(partsOf(*got, "skill")) != 1 {
		t.Errorf("%+v", *got)
	}
}

// An unreadable settings.json lists nothing for that Pi, and a machine
// with no Codex and no Pi lists an empty list, not null.
func TestNativeNothingIsEmptyList(t *testing.T) {
	sandbox(t)
	if v := ReadNative(); v == nil || len(v) != 0 {
		t.Errorf("%#v", v)
	}
}
