package library

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Rule is a file of guidance the agents ticked for it are given.
type Rule struct {
	Name string `json:"name"`
	// Paths are the globs of the files it is about, relative to the
	// project; none: it is read in every conversation
	Paths  []string `json:"paths,omitempty"`
	Body   string   `json:"body"`
	Agents []string `json:"agents"`
}

const (
	maxRuleBody  = 100_000
	maxRulePaths = 50
	maxRulePath  = 500
)

// RuleAgents lists the local targets that accept Library rules.
var RuleAgents = []string{}

func (r *Rule) check() error {
	if !commandNameRe.MatchString(r.Name) {
		return fmt.Errorf("rule name %q: use lowercase letters, digits, - and _, at most 64, not starting or ending with - or _", r.Name)
	}
	if strings.TrimSpace(r.Body) == "" {
		return errors.New("a rule needs what it says")
	}
	if len(r.Body) > maxRuleBody {
		return fmt.Errorf("a rule is at most %d bytes", maxRuleBody)
	}
	if len(r.Paths) > maxRulePaths {
		return fmt.Errorf("a rule names at most %d paths", maxRulePaths)
	}
	for _, p := range r.Paths {
		if p == "" || len(p) > maxRulePath || strings.ContainsAny(p, "\n\r") {
			return fmt.Errorf("the path %q: one glob a line, at most %d characters", p, maxRulePath)
		}
	}
	for _, a := range r.Agents {
		if base, _, _ := strings.Cut(a, "@wsl:"); !slices.Contains(RuleAgents, base) {
			return fmt.Errorf("%s can't be given rules", a)
		}
	}
	return nil
}

func (l *Library) rule(name string) *Rule {
	for _, r := range l.Rules {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// ---- changes ---------------------------------------------------------------

// cleanPaths are the globs as kept: one a line, each trimmed, no blank one
// and none twice, in the order given.
func cleanPaths(ps []string) []string {
	var out []string
	for _, p := range ps {
		for _, x := range strings.Split(strings.ReplaceAll(p, "\r\n", "\n"), "\n") {
			if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	return out
}

// SaveRule adds a rule, or replaces the one called old (renaming it: the
// files magpie wrote by the old name go).
func SaveRule(old string, r Rule) (*Result, error) {
	r.Name = strings.TrimSpace(r.Name)
	r.Paths = cleanPaths(r.Paths)
	r.Body = strings.TrimRight(strings.ReplaceAll(r.Body, "\r\n", "\n"), " \n\t")
	if err := r.check(); err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		if r.Name != old && l.rule(r.Name) != nil {
			return fmt.Errorf("the library already has a rule called %s", r.Name)
		}
		if old != "" {
			i := slices.IndexFunc(l.Rules, func(x *Rule) bool { return x.Name == old })
			if i < 0 {
				return fmt.Errorf("no rule called %s", old)
			}
			l.Rules = slices.Delete(l.Rules, i, i+1)
		}
		r.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(r.Agents))))
		l.Rules = append(l.Rules, &r)
		return nil
	})
}

// RuleAgentsSet sets which agents get a rule.
func RuleAgentsSet(name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		r := l.rule(name)
		if r == nil {
			return fmt.Errorf("no rule called %s", name)
		}
		x := *r
		x.Agents = agents
		if err := x.check(); err != nil {
			return err
		}
		r.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(agents))))
		return nil
	})
}

// RemoveRules takes the rules named out of the library, and the files
// magpie wrote of them, still as it wrote them, out of every agent.
func RemoveRules(names []string) (*Result, error) {
	if len(names) == 0 {
		return nil, errors.New("no rules to remove")
	}
	return change(func(l *Library) error {
		for _, n := range names {
			if l.rule(n) == nil {
				return fmt.Errorf("no rule called %s", n)
			}
		}
		l.Rules = slices.DeleteFunc(l.Rules, func(r *Rule) bool { return slices.Contains(names, r.Name) })
		return nil
	})
}

// ---- the page --------------------------------------------------------------

// RuleView is a library rule, and where each agent has it.
type RuleView struct {
	*Rule
	// Files are, for each agent it was written to, the file
	Files map[string]string `json:"files,omitempty"`
	// Problems are the agents it couldn't be given to, and why
	Problems map[string]string `json:"problems,omitempty"`
}

// RuleAgentView is an agent the Rules tab lists.
type RuleAgentView struct {
	ID string `json:"id"`
	// Dir is where its rules are; No is why magpie can't give it any
	Dir string `json:"dir,omitempty"`
	No  string `json:"no,omitempty"`
	// Paths: it keeps a rule to the files it names; one without reads
	// every rule always
	Paths bool `json:"paths,omitempty"`
}

// rulesView reports the definitions kept in the Library.
func (l *Library) rulesView(of func(string) map[string]string) ([]RuleView, []RuleAgentView) {
	views := []RuleView{}
	for _, r := range l.Rules {
		x := *r
		x.Agents = orNone(x.Agents)
		rv := RuleView{Rule: &x, Problems: of("rule:" + r.Name)}
		for id, a := range l.Applied {
			for _, f := range a.Rules {
				if f.Name == r.Name && slices.Contains(r.Agents, id) {
					if rv.Files == nil {
						rv.Files = map[string]string{}
					}
					rv.Files[id] = f.Path
				}
			}
		}
		views = append(views, rv)
	}
	return views, []RuleAgentView{}
}
