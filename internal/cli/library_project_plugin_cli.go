package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// projectPluginCmd lists and assigns Library plugins in a project through
// the same setter as the project card.
func projectPluginCmd(rest []string, usage func() error) error {
	if len(rest) == 0 {
		return usage()
	}
	verb, args := rest[0], rest[1:]
	if !slices.Contains([]string{"on", "add", "off", "rm", "remove", "list", "help", "-h", "--help"}, verb) {
		verb, args = "list", rest
	}
	if verb == "help" || verb == "-h" || verb == "--help" {
		fmt.Print("  " + libraryProjectUsage)
		return nil
	}
	if verb == "list" {
		asJSON := slices.Contains(args, "--json")
		args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" })
		if len(args) != 1 || strings.HasPrefix(args[0], "-") {
			return usage()
		}
		return listProjectPlugins(args[0], asJSON)
	}
	on := verb == "on" || verb == "add"
	if len(args) < 2 || strings.HasPrefix(args[0], "-") {
		return usage()
	}
	dir, err := projectDir(args[0])
	if err != nil {
		return err
	}
	v, err := library.Read(nil)
	if err != nil {
		return err
	}
	p := projectView(v, dir)
	if p == nil {
		return fmt.Errorf("%s isn't a project", dir)
	}
	// every name and agent is checked before anything is written
	var typed []string
	var agents []string
	given := false
	for _, a := range args[1:] {
		if s, ok := strings.CutPrefix(a, "agents="); ok && on {
			if agents, err = projectPluginAgents(v, s); err != nil {
				return err
			}
			given = true
			continue
		}
		if strings.HasPrefix(a, "-") || strings.Contains(a, "=") {
			return usage()
		}
		typed = addOnce(typed, a)
	}
	if len(typed) == 0 {
		return usage()
	}
	var picks []string
	for _, n := range typed {
		name, err := resolveProjectPlugin(v, p, n, on)
		if err != nil {
			return err
		}
		picks = append(picks, name)
	}
	if on && !given {
		agents = defaultPluginAgents(v, p)
	}
	if on && len(agents) == 0 {
		return fmt.Errorf("no agent here reads a project's skills, servers, subagents or hooks: name them with agents=a,b…")
	}
	var bad []string
	for _, name := range picks {
		var res *library.Result
		if on {
			res, err = library.ProjectPlugin(dir, name, agents)
		} else {
			res, err = library.ProjectPlugin(dir, name, nil)
		}
		if err != nil {
			return err
		}
		if v, err = library.Read(res.Problems); err != nil {
			return err
		}
		if p = projectView(v, dir); p == nil {
			return fmt.Errorf("%s isn't a project", dir)
		}
		if why := projectPluginProblem(v, p, name); why != "" {
			bad = append(bad, name)
			fmt.Println(amber.Render("!"), name, muted.Render("not written:"), why)
			continue
		}
		if !on {
			fmt.Println(green.Render("✓"), name, "taken out of", dir)
		} else {
			fmt.Println(green.Render("✓"), name, "→", strings.Join(p.Plugins[name], ", "))
		}
	}
	if why := p.Problems[""]; why != "" {
		fmt.Println(amber.Render("!"), dir+":", why)
	}
	if len(bad) > 0 {
		return fmt.Errorf("%s not written in %s", strings.Join(bad, ", "), dir)
	}
	return nil
}

// resolveProjectPlugin is the library plugin a name stands for. Off takes only
// one the project has.
func resolveProjectPlugin(v *library.View, p *library.ProjectView, n string, on bool) (string, error) {
	if !strings.Contains(n, "@") {
		for _, b := range v.Plugins {
			if b.Name == n {
				if !on {
					if _, ok := p.Plugins[n]; !ok {
						return "", fmt.Errorf("%s has no plugin %s", p.Dir, n)
					}
				}
				return n, nil
			}
		}
	}
	if !on {
		if _, ok := p.Plugins[n]; ok {
			return n, nil // a library plugin taken out of the library since
		}
		return "", fmt.Errorf("%s has no plugin %s on", p.Dir, n)
	}
	return "", fmt.Errorf("no plugin called %s in the library (magpie library project plugin %s lists them)", n, quoteArg(p.Dir))
}

// projectPluginAgents is a comma list of agents, refused when magpie knows
// of nowhere the agent reads any part of a plugin from in a project.
func projectPluginAgents(v *library.View, s string) ([]string, error) {
	out := []string{}
	for _, a := range agentList(s) {
		found := false
		for _, x := range v.Agents {
			if (strings.EqualFold(x.ID, a) || strings.EqualFold(x.Name, a)) && pluginReader(x) {
				out, found = addOnce(out, x.ID), true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("magpie knows of nowhere %s reads a project's skills or servers from", a)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no agent named: off takes a plugin out")
	}
	return out, nil
}

func pluginReader(a library.AgentView) bool {
	return a.ProjectSkills != "" || a.ProjectMCP != ""
}

// defaultPluginAgents is who a library plugin turned on with no agents= is
// for: the agents the project's plugins are for already, else every agent
// here that reads some part of one in a project.
func defaultPluginAgents(v *library.View, p *library.ProjectView) []string {
	var all []string
	for _, a := range v.Agents {
		if pluginReader(a) && !a.Gone {
			all = append(all, a.ID)
		}
	}
	var used []string
	for _, ids := range p.Plugins {
		for _, id := range ids {
			if slices.Contains(all, id) && !slices.Contains(used, id) {
				used = append(used, id)
			}
		}
	}
	if len(used) > 0 {
		sort.Strings(used)
		return used
	}
	return all
}

// projectPluginProblem is why a plugin's row says "Not written" on the
// page: the first problem of one of its parts.
func projectPluginProblem(v *library.View, p *library.ProjectView, name string) string {
	for _, b := range v.Plugins {
		if b.Name != name {
			continue
		}
		var keys []string
		keys = append(keys, b.Skills...)
		for _, x := range b.MCP {
			keys = append(keys, "mcp:"+x)
		}
		for _, k := range keys {
			if why := p.Problems[k]; why != "" {
				return why
			}
		}
	}
	return ""
}

func listProjectPlugins(typed string, asJSON bool) error {
	dir, err := projectDir(typed)
	if err != nil {
		return err
	}
	v, err := library.Read(nil)
	if err != nil {
		return err
	}
	p := projectView(v, dir)
	if p == nil {
		return fmt.Errorf("%s isn't a project", dir)
	}
	type item struct {
		Name   string   `json:"name"`
		Source string   `json:"source"` // "magpie" for Library plugins
		On     bool     `json:"on"`
		Agents []string `json:"agents"`
	}
	items := []item{}
	names := make([]string, 0, len(v.Plugins))
	for _, b := range v.Plugins {
		names = append(names, b.Name)
	}
	sort.Strings(names)
	for _, n := range names {
		ids := p.Plugins[n]
		if ids == nil {
			ids = []string{}
		}
		items = append(items, item{n, "magpie", len(ids) > 0, ids})
	}
	if asJSON {
		return printJSON(map[string]any{"dir": p.Dir, "name": p.Name, "items": items})
	}
	fmt.Println(bold.Render(p.Name) + " " + muted.Render(p.Dir) + " " + muted.Render("plugins"))
	if len(items) == 0 {
		fmt.Println(" ", muted.Render("no plugins in the library"))
	}
	for _, it := range items {
		who := muted.Render("off")
		if it.On {
			who = "→ " + strings.Join(it.Agents, ", ")
		}
		fmt.Printf("  %s %s\n", bold.Render(it.Name), who)
	}
	return nil
}
