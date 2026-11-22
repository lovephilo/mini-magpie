package library

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// A project's choices carried to another folder, on this computer or
// another (#7278): magpie library project export writes them, apply gives
// them to a folder named there. Only what the project wants travels: the
// library's skills, servers, subagents, hooks and plugins it has and for
// which agents, its Pi packages and its own instructions. The second
// folder gets its own ownership records through the Library's writers.
// The export omits keys, sign-ins and other projects.
//
// What the choices need from the library goes along too, as far as it can
// without a secret: a hook's and a subagent's definition, a skill's and a
// plugin's source, a server's name only (its settings can hold a key). A
// hook or subagent the other library lacks is saved unassigned. Project
// assignments for unsupported agents are reported when applied.

// ProjectExportKind is what an export file says it is.
const ProjectExportKind = "magpie-project"

type ProjectExport struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	// Dir is the folder it was taken from, for the reader alone: apply
	// gives the choices to the folder it's told
	Dir         string              `json:"dir,omitempty"`
	Copy        bool                `json:"copy,omitempty"`
	Skills      map[string][]string `json:"skills,omitempty"`
	Servers     map[string][]string `json:"servers,omitempty"`
	Subagents   map[string][]string `json:"subagents,omitempty"`
	Hooks       map[string][]string `json:"hooks,omitempty"`
	Plugins     map[string][]string `json:"plugins,omitempty"`
	Pi          map[string]string   `json:"pi,omitempty"`
	ServersOff  map[string][]string `json:"serversOff,omitempty"`
	SkillsOff   map[string][]string `json:"skillsOff,omitempty"`
	Instr       string              `json:"instr,omitempty"`
	InstrAgents []string            `json:"instrAgents,omitempty"`
	Need        ExportNeeds         `json:"need"`
}

// ExportNeeds are the library's things an export's choices name.
type ExportNeeds struct {
	// Skills and Plugins are their sources, "" for one kept only here
	Skills  map[string]string `json:"skills,omitempty"`
	Plugins map[string]string `json:"plugins,omitempty"`
	// Bundles are the plugins the hooks and subagents named came with,
	// which bring them
	Hooks     []ExportHook     `json:"hooks,omitempty"`
	Subagents []ExportSubagent `json:"subagents,omitempty"`
}

// ExportHook is a hook as an export carries it: a plugin's names its
// plugin, which brings it, and nothing else.
type ExportHook struct {
	Name        string `json:"name"`
	Bundle      string `json:"bundle,omitempty"`
	Description string `json:"description,omitempty"`
	Event       string `json:"event,omitempty"`
	Matcher     string `json:"matcher,omitempty"`
	Command     string `json:"command,omitempty"`
	Timeout     int    `json:"timeout,omitempty"`
}

// ExportSubagent is a subagent as an export carries it.
type ExportSubagent struct {
	Name        string   `json:"name"`
	Bundle      string   `json:"bundle,omitempty"`
	Description string   `json:"description,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Model       string   `json:"model,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	MCP         []string `json:"mcp,omitempty"`
}

// ExportProject is a project's choices and what they need of the library.
func ExportProject(dir string) (*ProjectExport, error) {
	l, err := loadLocked()
	if err != nil {
		return nil, err
	}
	l.followSubagentFiles()
	p := l.project(dir)
	if p == nil {
		return nil, fmt.Errorf("no project %s", dir)
	}
	e := &ProjectExport{
		Kind: ProjectExportKind, Version: 1, Dir: p.Dir, Copy: p.Copy,
		Skills: maps.Clone(p.Skills), Servers: maps.Clone(p.Servers),
		Subagents: maps.Clone(p.Subagents), Hooks: maps.Clone(p.Hooks),
		Plugins: maps.Clone(p.Plugins), Pi: maps.Clone(p.Pi),
		ServersOff: maps.Clone(p.ServersOff), SkillsOff: maps.Clone(p.SkillsOff),
		Instr: p.Instr, InstrAgents: slices.Clone(p.InstrAgents),
	}
	for _, n := range slices.Sorted(maps.Keys(p.Skills)) {
		if e.Need.Skills == nil {
			e.Need.Skills = map[string]string{}
		}
		e.Need.Skills[n] = ""
		if s := l.skill(n); s != nil && s.Source.remote() {
			e.Need.Skills[n] = s.Source.String()
		}
	}
	for _, n := range slices.Sorted(maps.Keys(p.Plugins)) {
		if e.Need.Plugins == nil {
			e.Need.Plugins = map[string]string{}
		}
		e.Need.Plugins[n] = ""
		if pl := l.plugin(n); pl != nil && !isLocalPath(pl.Source) {
			e.Need.Plugins[n] = pl.Source
		}
	}
	for _, n := range slices.Sorted(maps.Keys(p.Hooks)) {
		h := l.hook(n)
		if h == nil {
			continue
		}
		x := ExportHook{Name: h.Name, Bundle: h.Bundle}
		if h.Bundle == "" {
			x.Description, x.Event, x.Matcher, x.Command, x.Timeout = h.Description, h.Event, h.Matcher, h.Command, h.Timeout
		}
		e.Need.Hooks = append(e.Need.Hooks, x)
	}
	for _, n := range slices.Sorted(maps.Keys(p.Subagents)) {
		s := l.subagent(n)
		if s == nil {
			continue
		}
		x := ExportSubagent{Name: s.Name, Bundle: s.Bundle}
		if s.Bundle == "" {
			x.Description, x.Prompt, x.Model = s.Description, s.Prompt, s.Model
			x.Skills, x.MCP = slices.Clone(s.Skills), slices.Clone(s.MCP)
		}
		e.Need.Subagents = append(e.Need.Subagents, x)
	}
	return e, nil
}

// isLocalPath is whether a source names a folder on this computer, which
// another can't reach.
func isLocalPath(s string) bool {
	return s == "" || filepath.IsAbs(s) || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~") ||
		len(s) > 1 && s[1] == ':' // C:\…
}

// ProjectApplied is what ApplyProject did: Saved the hooks and subagents it put
// in the library from the export, Missing what it left out and why, Res
// each write's outcome.
type ProjectApplied struct {
	Saved   []string
	Missing []string
	Res     []*Result
}

// ApplyProject gives a folder the choices of an export, adding it as a
// project first when it isn't one. It adds supported choices and keeps the
// destination's existing selections, including those from older builds.
func ApplyProject(dir string, e *ProjectExport) (*ProjectApplied, error) {
	if e == nil || e.Kind != ProjectExportKind {
		return nil, errors.New("not a project export (magpie library project export writes one)")
	}
	if e.Version != 1 {
		return nil, fmt.Errorf("a project export of version %d, newer than this magpie reads", e.Version)
	}
	out := &ProjectApplied{}
	add := func(res *Result, err error, what string) {
		if res != nil {
			out.Res = append(out.Res, res)
		}
		if err != nil {
			out.Missing = append(out.Missing, what+": "+err.Error())
		}
	}
	if at, err := ProjectAt(dir); err != nil {
		return nil, err
	} else if at == "" {
		res, err := AddProject(dir)
		if err != nil {
			return nil, err
		}
		out.Res = append(out.Res, res)
	} else {
		dir = at
	}
	l, err := loadLocked()
	if err != nil {
		return nil, err
	}
	// the hooks and subagents the export defines and this library lacks
	for _, h := range e.Need.Hooks {
		if l.hook(h.Name) != nil || h.Bundle != "" || h.Command == "" {
			continue
		}
		res, err := SaveHook("", Hook{Name: h.Name, Description: h.Description, Event: h.Event, Matcher: h.Matcher, Command: h.Command, Timeout: h.Timeout})
		add(res, err, "hook "+h.Name)
		if err == nil {
			out.Saved = append(out.Saved, "hook "+h.Name)
		}
	}
	for _, s := range e.Need.Subagents {
		if l.subagent(s.Name) != nil || s.Bundle != "" || s.Prompt == "" {
			continue
		}
		res, err := SaveSubagent("", Subagent{Name: s.Name, Description: s.Description, Prompt: s.Prompt, Model: s.Model, Skills: s.Skills, MCP: s.MCP, Agents: []string{}})
		add(res, err, "subagent "+s.Name)
		if err == nil {
			out.Saved = append(out.Saved, "subagent "+s.Name)
		}
	}
	res, err := change(func(l *Library) error {
		p := l.project(dir)
		if p == nil {
			return fmt.Errorf("no project %s", dir)
		}
		l.applyProjectChoices(p, e, out)
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Res = append(out.Res, res)
	return out, nil
}

func (l *Library) applyProjectChoices(p *Project, e *ProjectExport, out *ProjectApplied) {
	// Only the export's choices are checked here. Saved destination IDs
	// may include agents whose project adapters are gone.
	supported := func(what string, want []string, takes func(string) bool) []string {
		var ids, skipped []string
		for _, id := range want {
			if takes != nil && takes(id) {
				ids = set(ids, id, true)
			} else {
				skipped = set(skipped, id, true)
			}
		}
		if len(skipped) > 0 {
			out.Missing = append(out.Missing, what+": project assignments are unsupported for "+strings.Join(skipped, ", "))
		}
		return ids
	}
	merge := func(have, ids []string) []string {
		for _, id := range ids {
			have = set(have, id, true)
		}
		return have
	}
	assign := func(picks *map[string][]string, name string, ids []string) {
		if *picks == nil {
			*picks = map[string][]string{}
		}
		(*picks)[name] = merge((*picks)[name], ids)
	}
	lacks := func(what, source string) {
		m := what + ": not in this library"
		if source != "" {
			m += " (install it from " + source + ")"
		}
		out.Missing = append(out.Missing, m)
	}
	if e.Copy {
		p.Copy = true
	}
	for _, n := range slices.Sorted(maps.Keys(e.Skills)) {
		what := "skill " + n
		ids := supported(what, e.Skills[n], func(id string) bool { return ProjectSkillsDir(id) != "" })
		if len(ids) == 0 {
			continue
		}
		if l.skill(n) == nil {
			lacks(what, e.Need.Skills[n])
			continue
		}
		assign(&p.Skills, n, ids)
	}
	for _, n := range slices.Sorted(maps.Keys(e.Servers)) {
		what := "server " + n
		ids := supported(what, e.Servers[n], func(id string) bool { return ProjectMCPFile(id) != "" })
		if len(ids) == 0 {
			continue
		}
		if l.server(n) == nil {
			lacks(what, "")
			continue
		}
		assign(&p.Servers, n, ids)
	}
	for _, n := range slices.Sorted(maps.Keys(e.Plugins)) {
		what := "plugin " + n
		ids := supported(what, e.Plugins[n], projectPluginAgent)
		if len(ids) == 0 {
			continue
		}
		b := l.plugin(n)
		if b == nil {
			lacks(what, e.Need.Plugins[n])
			continue
		}
		if err := b.checkProjectParts(); err != nil {
			out.Missing = append(out.Missing, what+": "+err.Error())
			continue
		}
		assign(&p.Plugins, n, ids)
	}
	bundle := func(kind, n string) string {
		for _, h := range e.Need.Hooks {
			if kind == "hook" && h.Name == n && h.Bundle != "" {
				return " (it comes with the plugin " + h.Bundle + ")"
			}
		}
		for _, s := range e.Need.Subagents {
			if kind == "subagent" && s.Name == n && s.Bundle != "" {
				return " (it comes with the plugin " + s.Bundle + ")"
			}
		}
		return ""
	}
	for _, n := range slices.Sorted(maps.Keys(e.Subagents)) {
		if l.subagent(n) == nil {
			out.Missing = append(out.Missing, "subagent "+n+": not in this library"+bundle("subagent", n))
			continue
		}
		supported("subagent "+n, e.Subagents[n], nil)
	}
	for _, n := range slices.Sorted(maps.Keys(e.Hooks)) {
		if l.hook(n) == nil {
			out.Missing = append(out.Missing, "hook "+n+": not in this library"+bundle("hook", n))
			continue
		}
		supported("hook "+n, e.Hooks[n], nil)
	}
	for _, src := range slices.Sorted(maps.Keys(e.Pi)) {
		if _, ok := p.Pi[src]; ok {
			continue // the folder's own say stays
		}
		state := e.Pi[src]
		if err := checkProjectPi(src, state); err != nil {
			out.Missing = append(out.Missing, "Pi package "+src+": "+err.Error())
			continue
		}
		p.setPi(src, state)
	}
	for _, n := range slices.Sorted(maps.Keys(e.ServersOff)) {
		supported("server "+n+" off", e.ServersOff[n], nil)
	}
	for _, n := range slices.Sorted(maps.Keys(e.SkillsOff)) {
		supported("skill "+n+" off", e.SkillsOff[n], nil)
	}
	if e.Instr != "" {
		ids := supported("instructions", e.InstrAgents, func(id string) bool { return ProjectInstrFile(id) != "" })
		if p.Instr == "" && (len(ids) > 0 || len(e.InstrAgents) == 0) {
			p.Instr = projectInstrText(e.Instr)
			p.InstrAgents = merge(p.InstrAgents, ids)
		}
	}
}
