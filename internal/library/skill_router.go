package library

// The skill router gives an agent one skill, magpie-skills, that lists
// the Library skills it can load. The entry links to a directory Magpie
// writes for that skills folder. It contains SKILL.md and hidden links
// to the listed skills. Direct skills, manual skills and skills the
// agent already reads from ~/.agents/skills keep their own links.
//
// Pi gets a stub for each routed skill it offers in its /skill picker,
// unless another agent also reads the folder and would include the
// stub in its prompt. A target that needs copies or shares the global
// skills folder keeps its individual entries.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// RouterSkill is the name of the one skill the router gives an agent.
const RouterSkill = "magpie-skills"

// SkillDirect is Skill.Router for a skill the router leaves out: each
// agent given it keeps its own link, as with the router off.
const SkillDirect = "direct"

// Why an agent's folder keeps every skill's own link with the router on.
const (
	routerCopies    = "copies"    // it is given copies, which a link can't list
	routerLiveAgent = "liveagent" // it uses only the skills picked in its list
	routerShared    = "shared"    // its folder is ~/.agents/skills, read by many
	routerTaken     = "taken"     // the library has a skill called magpie-skills
	routerOwn       = "own"       // its folder has a magpie-skills of its own
	routerNone      = "none"      // its folder takes it, but no skill is listed there
)

// routerDescMax is the most a SKILL.md's description may be: Codex
// refuses a skill whose description is longer.
const routerDescMax = 1024

// SetSkillRouter turns the router on or off: on, each agent that can take
// it is given magpie-skills in place of the links of the skills it lists;
// off, their own links again.
func SetSkillRouter(on bool) (*Result, error) {
	return change(func(l *Library) error {
		l.SkillRouter = on
		return nil
	})
}

// SkillRouterHow lists a skill in the router, or keeps it each agent's
// own link (direct); the agents are written again at once.
func SkillRouterHow(name string, direct bool) (*Result, error) {
	return change(func(l *Library) error {
		s := l.skill(name)
		if s == nil {
			return fmt.Errorf("no skill called %s", name)
		}
		s.Router = ""
		if direct {
			s.Router = SkillDirect
		}
		return nil
	})
}

// routerRoot is where magpie writes the router's folders.
func routerRoot() string { return filepath.Join(settings.Dir(), "skill-router") }

// routerDir is the folder the router entry in the skills folder dir leads
// to: one for each folder, since what it lists is that folder's.
func routerDir(dir string) string {
	h := sha256.Sum256([]byte(realDir(dir)))
	return filepath.Join(routerRoot(), hex.EncodeToString(h[:6]))
}

// routerOurs is whether the entry at p is magpie's router entry.
func routerOurs(p string) bool {
	to, ok := linkTarget(p)
	if ok {
		return within(filepath.Clean(to), routerRoot())
	}
	return false
}

// routerWhy is "" for an agent whose skills folder can take the router,
// or why it keeps each skill's own link.
func (l *Library) routerWhy(t *Target, cp bool) string {
	switch {
	case cp:
		return routerCopies
	case t.Agent.ID == "liveagent":
		return routerLiveAgent
	case realDir(t.Skills) == realDir(sharedSkillsDir()):
		return routerShared
	case l.skill(RouterSkill) != nil:
		return routerTaken
	}
	p := filepath.Join(t.Skills, RouterSkill)
	if _, err := os.Lstat(p); err == nil && !routerOurs(p) {
		return routerOwn
	}
	return ""
}

// routable is whether the router may list s: not kept direct, and not one
// for the user alone to type.
func routable(s *Skill) bool {
	if s == nil || s.Router == SkillDirect {
		return false
	}
	m, _ := readMeta(skillDir(s.Name))
	return !m.Manual
}

// routedFor are the skills the router lists in agent t's folder, which it
// then gives no link of their own, for t and the agents reading the same
// folder (sharers); none with the router off, or for a folder that can't
// take it. inShared is whether t finds a skill in ~/.agents/skills anyway.
func (l *Library) routedFor(t *Target, sharers []string, cp bool, inShared func(*Skill) bool) map[string]bool {
	if !l.SkillRouter || t.Gone || l.routerWhy(t, cp) != "" {
		return nil
	}
	out := map[string]bool{}
	for _, s := range l.Skills {
		if !(s.gives(t.Agent.ID) || slices.ContainsFunc(sharers, s.gives)) || !routable(s) || inShared(s) {
			continue
		}
		// the agent's own skill by that name, or one blocked, stays as it
		// is: the user settles it as with the router off
		q := filepath.Join(t.Skills, s.Name)
		if l.blockedSkills[realDir(q)] {
			continue
		}
		if _, err := os.Lstat(q); err == nil && !ours(q, s.Name) && !routerOurs(q) && realDir(q) != realDir(skillDir(s.Name)) {
			continue
		}
		out[s.Name] = true
	}
	return out
}

// placeRouter writes the router's folder for t's skills folder with the
// skills routed, and its entry in the folder; with none routed, the entry
// magpie made there goes, and its folder.
func (l *Library) placeRouter(t *Target, routed, slash map[string]bool, a *Applied, res *Result) {
	id := t.Agent.ID
	p := filepath.Join(t.Skills, RouterSkill)
	dir := routerDir(t.Skills)
	if len(routed) == 0 {
		if a.Router {
			if routerOurs(p) {
				if err := unlink(p); err != nil {
					res.fail(id, "skill:"+RouterSkill, err)
					return
				}
				res.changed(id)
			}
			os.RemoveAll(dir)
			a.Router = false
		}
		l.removeRouterCommands(t, a, res)
		return
	}
	changed, at, err := writeRouter(dir, t.Skills, routed)
	if err != nil {
		res.fail(id, "skill:"+RouterSkill, err)
		return
	}
	placeStubs(t, slash, at, res)
	if !routerOurs(p) || realDir(p) != realDir(dir) {
		unlink(p) // magpie's, to an old folder: routerWhy left a user's alone
		if err := os.MkdirAll(t.Skills, 0o755); err != nil {
			res.fail(id, "skill:"+RouterSkill, err)
			return
		}
		if err := dirLink(dir, p); err != nil {
			res.fail(id, "skill:"+RouterSkill, err)
			return
		}
		changed = true
	}
	a.Router = true
	if changed {
		res.changed(id)
	}
	l.removeRouterCommands(t, a, res)
}

// writeRouter writes the router's folder dir for the skills folder at
// skills: a link under .skills to each skill routed, and the SKILL.md
// that lists them. It reports whether anything there changed.
func writeRouter(dir, skills string, routed map[string]bool) (bool, map[string]string, error) {
	names := slices.Sorted(func(yield func(string) bool) {
		for n := range routed {
			if !yield(n) {
				return
			}
		}
	})
	links := filepath.Join(dir, ".skills")
	if err := os.MkdirAll(links, 0o755); err != nil {
		return false, nil, err
	}
	changed := false
	es, _ := os.ReadDir(links)
	for _, e := range es {
		if !routed[e.Name()] {
			if err := os.RemoveAll(filepath.Join(links, e.Name())); err != nil {
				return false, nil, err
			}
			changed = true
		}
	}
	type entry struct {
		name, desc, at string
		code           bool
	}
	var list []entry
	ats := map[string]string{}
	for _, n := range names {
		q := filepath.Join(links, n)
		if to, ok := linkTarget(q); !ok || filepath.Clean(to) != filepath.Clean(skillDir(n)) {
			os.RemoveAll(q)
			// no link here (Windows without the right to): the library's
			// own folder is read instead (routedAt)
			if dirLink(skillDir(n), q) == nil {
				changed = true
			}
		}
		at := filepath.Join(routedAt(dir, skills, n), "SKILL.md")
		m, _ := readMeta(skillDir(n))
		list = append(list, entry{n, m.Description, at, hasCode(skillDir(n))})
		ats[n] = at
	}
	var b strings.Builder
	desc := routerDesc(names, func(i int) string { return list[i].desc })
	q, _ := json.Marshal(desc)
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n---\n\n", RouterSkill, q)
	b.WriteString("# The user's skills\n\n")
	b.WriteString("Each skill below is a folder of instructions, and often scripts or templates, for one kind of task. ")
	b.WriteString("When a task matches a skill's description, read that skill's SKILL.md at the exact path given before you start (it is there, so don't search for it), and follow it. ")
	b.WriteString("A file or script a skill names is in that skill's own folder, beside its SKILL.md.\n\n")
	if slices.ContainsFunc(list, func(e entry) bool { return e.code }) {
		fmt.Fprintf(&b, "A skill marked with code has a %s: magpie's MCP router runs it in its run_code tool as `skills.<name>(args)` (- as _), calling the router's tools, in one step. Its SKILL.md says which args it takes.\n\n", SkillCode)
	}
	for _, e := range list {
		fmt.Fprintf(&b, "## %s\n\n", e.name)
		if e.desc != "" {
			b.WriteString(e.desc + "\n\n")
		}
		fmt.Fprintf(&b, "SKILL.md: `%s`\n\n", e.at)
		if e.code {
			fmt.Fprintf(&b, "With code: `skills.%s(args)` in run_code\n\n", strings.ReplaceAll(e.name, "-", "_"))
		}
	}
	md := filepath.Join(dir, "SKILL.md")
	if old, err := os.ReadFile(md); err == nil && string(old) == b.String() {
		return changed, ats, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, nil, err
	}
	tmp := md + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return false, nil, err
	}
	return true, ats, os.Rename(tmp, md)
}

// routedAt is the folder of the routed skill n the router's SKILL.md
// names: through the agent's own skills folder, where the router's folder
// dir links to it, else the library's own.
func routedAt(dir, skills, n string) string {
	if to, ok := linkTarget(filepath.Join(dir, ".skills", n)); ok && filepath.Clean(to) == filepath.Clean(skillDir(n)) {
		return filepath.Join(realDir(skills), RouterSkill, ".skills", n)
	}
	return skillDir(n)
}

// removeRouterCommands withdraws only matching files recorded by the
// former router command writer. Edited files remain the user's.
func (l *Library) removeRouterCommands(t *Target, a *Applied, res *Result) {
	if len(a.RouterCommands) == 0 {
		return
	}
	if l.kept == nil {
		l.kept = newBackups()
	}
	a.RouterCommands = syncOwnFiles(t, "command", a.RouterCommands, nil, l.kept, res)
}

// routerDesc is the router's description: what it is, then each skill's
// name with the start of its own description, cut to what Codex takes.
func routerDesc(names []string, desc func(int) string) string {
	const head = "The user's skills. Read this before any task one of them may fit, to find the skill and read its SKILL.md: "
	short := func(d string, n int) string {
		if i := strings.IndexAny(d, ".。;；\n"); i > 0 {
			d = d[:i]
		}
		if r := []rune(d); len(r) > n {
			d = strings.TrimSpace(string(r[:n])) + "…"
		}
		return d
	}
	for _, n := range []int{80, 40, 20, 0} {
		parts := make([]string, len(names))
		for i, name := range names {
			parts[i] = name
			if d := short(desc(i), n); n > 0 && d != "" {
				parts[i] += " (" + d + ")"
			}
		}
		if s := head + strings.Join(parts, "; ") + "."; len(s) <= routerDescMax {
			return s
		}
	}
	s := head + strings.Join(names, ", ")
	if len(s) > routerDescMax-1 {
		r := []rune(s[:routerDescMax-len("…")])
		s = strings.TrimRight(string(r[:len(r)-1]), ", ") + "…"
	}
	return s
}

// slashAgent reports whether Pi offers a manual skill in its picker
// while leaving its description out of the model's prompt.
func slashAgent(t *Target) bool {
	return t != nil && t.Agent != nil && t.Agent.Plugin == "" && t.Agent.ID == "pi"
}

// slashFor are the skills routed in t's folder that get a stub there to
// type them by: none when t, or another agent that reads this folder (the
// very same one, or as its SkillsAlso: Alma reads Codex's), would put a
// stub's description in its prompt, and none for a skill only the model
// calls (user-invocable: false).
func slashFor(t *Target, all []*Target, sharers []string, routed map[string]bool) map[string]bool {
	if len(routed) == 0 || !slashAgent(t) {
		return nil
	}
	for _, o := range all {
		if o == t || o.Skills == "" {
			continue
		}
		reads := slices.Contains(sharers, o.Agent.ID) || slices.Contains(o.SkillsAlso, t.Agent.ID)
		if reads && !slashAgent(o) {
			return nil
		}
	}
	out := map[string]bool{}
	for n := range routed {
		if m, _ := readMeta(skillDir(n)); m.Typed == nil || *m.Typed {
			out[n] = true
		}
	}
	return out
}

// stubsDir is the folder of the stubs for the skills folder dir, beside
// the router's own (routerDir), so an agent that looks for skills in
// every folder under magpie-skills finds none of them there.
func stubsDir(dir string) string { return routerDir(dir) + "-slash" }

// stubOf is whether the entry at p is magpie's stub of a skill: a link
// into the router's folders by another name than the router's.
func stubOf(p string) bool { return filepath.Base(p) != RouterSkill && routerOurs(p) }

// dropStubs takes out of t's folder each stub of magpie's that isn't to
// stay (keep), and its folder. It runs before the folder's links are
// written, so a skill no longer routed gets its link where its stub was.
func dropStubs(t *Target, keep map[string]bool, res *Result) {
	es, _ := os.ReadDir(t.Skills)
	for _, e := range es {
		p := filepath.Join(t.Skills, e.Name())
		if keep[e.Name()] || !stubOf(p) {
			continue
		}
		if err := unlink(p); err != nil {
			res.fail(t.Agent.ID, "skill:"+e.Name(), err)
			continue
		}
		res.changed(t.Agent.ID)
	}
	sd := stubsDir(t.Skills)
	if len(keep) == 0 {
		os.RemoveAll(sd)
		return
	}
	es, _ = os.ReadDir(sd)
	for _, e := range es {
		if !keep[e.Name()] {
			os.RemoveAll(filepath.Join(sd, e.Name()))
		}
	}
}

// stubText is the SKILL.md of the stub of the skill n, whose own SKILL.md
// is at: its name, description and argument hint, for the user alone to
// type, and where its instructions are.
func stubText(n string, m meta, at string) string {
	desc := m.Description
	if desc == "" {
		desc = n
	}
	var b strings.Builder
	q, _ := json.Marshal(desc)
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n", n, q)
	if m.Hint != "" {
		h, _ := json.Marshal(m.Hint)
		fmt.Fprintf(&b, "argument-hint: %s\n", h)
	}
	b.WriteString("disable-model-invocation: true\n---\n\n")
	fmt.Fprintf(&b, "The user called up the skill %s. Its instructions are in its SKILL.md at `%s`: read that file now, before anything else (it is there, so don't search for it), and follow it for this task. ", n, at)
	b.WriteString("A file or script it names is in that skill's own folder, beside its SKILL.md.\n")
	return b.String()
}

// writeIfNot writes s to the file p unless it holds s already, and says
// whether it wrote.
func writeIfNot(p, s string) (bool, error) {
	if old, err := os.ReadFile(p); err == nil && string(old) == s {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(s), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, p)
}

// placeStubs writes the stub of each skill in slash and links it into t's
// folder by the skill's name; at is where each one's SKILL.md is read
// (writeRouter). An entry there that isn't magpie's is left as it is:
// routedFor routes no skill with one.
func placeStubs(t *Target, slash map[string]bool, at map[string]string, res *Result) {
	id := t.Agent.ID
	sd := stubsDir(t.Skills)
	for _, n := range slices.Sorted(maps.Keys(slash)) {
		if at[n] == "" {
			continue
		}
		m, _ := readMeta(skillDir(n))
		d := filepath.Join(sd, n)
		w1, err := writeIfNot(filepath.Join(d, "SKILL.md"), stubText(n, m, at[n]))
		if err != nil {
			res.fail(id, "skill:"+n, err)
			continue
		}
		p := filepath.Join(t.Skills, n)
		if to, ok := linkTarget(p); ok && filepath.Clean(to) == filepath.Clean(d) {
			if w1 {
				res.changed(id)
			}
			continue
		}
		if _, err := os.Lstat(p); err == nil {
			if !stubOf(p) {
				continue
			}
			unlink(p) // magpie's, to an old folder
		}
		if err := dirLink(d, p); err != nil {
			res.fail(id, "skill:"+n, err)
			continue
		}
		res.changed(id)
	}
}
