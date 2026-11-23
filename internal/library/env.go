package library

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// Pi receives Library variables through its magpie-env.ts extension.
// Applied.Env keeps the name and value of each variable magpie wrote.

// EnvVar is a variable the agents ticked for it are given.
type EnvVar struct {
	Name   string   `json:"name"`
	Value  string   `json:"value"`
	Agents []string `json:"agents"`
}

// EnvEntry is a variable magpie wrote into an agent, with its value.
type EnvEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// envAgents are the agents magpie can give variables to.
var envAgents = []string{"pi"}

const (
	maxEnvName  = 128
	maxEnvValue = 8192
)

var envName = lazyre.New(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (e *EnvVar) check() error {
	if !envName.MatchString(e.Name) || len(e.Name) > maxEnvName {
		return fmt.Errorf("%q isn't a variable name: letters, digits and _, not starting with a digit", e.Name)
	}
	if strings.ContainsRune(e.Value, 0) || !utf8.ValidString(e.Value) || len(e.Value) > maxEnvValue {
		return fmt.Errorf("%s has a value that can't be written into an agent's settings", e.Name)
	}
	return nil
}

func checkEnvAgents(agents []string) error {
	for _, a := range agents {
		if !slices.Contains(envAgents, a) {
			return fmt.Errorf("magpie has no settings for variables in %s", a)
		}
	}
	return nil
}

func (l *Library) env(name string) *EnvVar {
	for _, e := range l.Env {
		if e.Name == name {
			return e
		}
	}
	return nil
}

// envFile is the path of Pi's Library variables extension.
func envFile(t *Target) string {
	if t.Agent.Plugin == "" && t.Agent.ID == "pi" && t.Agent.Dir != "" {
		return piEnvPath(t.Agent.Dir)
	}
	return ""
}

func (l *Library) syncEnv(t *Target, b *backups, res *Result) {
	path := envFile(t)
	if path == "" {
		return
	}
	id := t.Agent.ID
	a := l.applied(id)
	want := map[string]string{}
	for _, e := range l.Env {
		// no value is a variable carried without its key: nothing to give
		if slices.Contains(e.Agents, id) && e.Value != "" {
			want[e.Name] = e.Value
		}
	}
	if len(a.Env) == 0 && len(want) == 0 {
		return
	}
	failAll := func(err error) {
		for _, n := range slices.Sorted(maps.Keys(want)) {
			res.fail(id, "env:"+n, err)
		}
		if len(want) == 0 {
			res.fail(id, "env", err)
		}
	}
	cur, err := readPiEnv(path)
	if err != nil {
		failAll(err)
		return
	}
	var kept []EnvEntry
	set := map[string]string{}
	var del []string
	mine := map[string]bool{} // names whose record stands, or whose value magpie is writing
	for _, rec := range a.Env {
		v, there := cur[rec.Name]
		switch w, wanted := want[rec.Name]; {
		case !there || v != rec.Value:
			// gone, or changed by the user: theirs now
		case wanted && w == rec.Value:
			kept = append(kept, rec)
			mine[rec.Name] = true
		case wanted:
			set[rec.Name] = w
			kept = append(kept, EnvEntry{Name: rec.Name, Value: w})
			mine[rec.Name] = true
		default:
			del = append(del, rec.Name)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(want)) {
		if mine[n] {
			continue
		}
		if v, there := cur[n]; there {
			// the user's own: the same value is no change, another is
			// never written over it
			if v != want[n] {
				res.fail(id, "env:"+n, fmt.Errorf("%s already sets %s to another value: magpie leaves it as it is", path, n))
			}
			continue
		}
		if t.Gone {
			continue
		}
		set[n] = want[n]
		kept = append(kept, EnvEntry{Name: n, Value: want[n]})
	}
	if len(set) == 0 && len(del) == 0 {
		a.Env = kept
		return
	}
	if err := b.keep(id, path); err != nil {
		failAll(err)
		return
	}
	if err := writePiEnv(path, set, del); err != nil {
		failAll(fmt.Errorf("%s: %w", path, err))
		return
	}
	res.changed(id)
	a.Env = kept
}

// ---- changes ---------------------------------------------------------------

// SaveEnv adds a variable, or replaces the one called old (renaming it).
func SaveEnv(old string, e EnvVar) (*Result, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	if err := checkEnvAgents(e.Agents); err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		if e.Name != old && l.env(e.Name) != nil {
			return fmt.Errorf("the library already has a variable called %s", e.Name)
		}
		if old != "" {
			i := slices.IndexFunc(l.Env, func(x *EnvVar) bool { return x.Name == old })
			if i < 0 {
				return fmt.Errorf("no variable called %s", old)
			}
			l.Env = slices.Delete(l.Env, i, i+1)
		}
		e.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(e.Agents))))
		l.Env = append(l.Env, &e)
		return nil
	})
}

// EnvAgents sets which agents get a variable.
func EnvAgents(name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		e := l.env(name)
		if e == nil {
			return fmt.Errorf("no variable called %s", name)
		}
		if err := checkEnvAgents(agents); err != nil {
			return err
		}
		e.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(agents))))
		return nil
	})
}

// RemoveEnv takes a variable out of the library, and what magpie wrote of
// it out of every agent.
func RemoveEnv(name string) (*Result, error) {
	return change(func(l *Library) error {
		if l.env(name) == nil {
			return fmt.Errorf("no variable called %s", name)
		}
		l.Env = slices.DeleteFunc(l.Env, func(e *EnvVar) bool { return e.Name == name })
		return nil
	})
}

// ---- the page --------------------------------------------------------------

// EnvView is a library variable, and why an agent couldn't be given it.
type EnvView struct {
	*EnvVar
	Problems map[string]string `json:"problems,omitempty"`
}

// EnvAgentView is an agent the Variables tab lists: File is where its
// variables are, No why magpie can't give it any.
type EnvAgentView struct {
	ID   string `json:"id"`
	File string `json:"file,omitempty"`
	No   string `json:"no,omitempty"`
}

func (l *Library) envView(targets []*Target, of func(string) map[string]string) ([]EnvView, []EnvAgentView) {
	agents := []EnvAgentView{}
	for _, t := range targets {
		if f := envFile(t); f != "" {
			agents = append(agents, EnvAgentView{ID: t.Agent.ID, File: f})
		}
	}
	vars := []EnvView{}
	for _, e := range l.Env {
		c := *e
		c.Agents = orNone(c.Agents)
		ev := EnvView{EnvVar: &c, Problems: of("env:" + e.Name)}
		vars = append(vars, ev)
	}
	return vars, agents
}
