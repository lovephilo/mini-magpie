package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// projectServerAgents accepts comma-separated agents with a project MCP file.
func projectServerAgents(v *library.View, s string) ([]string, error) {
	out := []string{}
	for _, a := range agentList(s) {
		var id string
		for _, x := range v.Agents {
			if (strings.EqualFold(x.ID, a) || strings.EqualFold(x.Name, a)) && x.ProjectMCP != "" {
				id = x.ID
			}
		}
		if id == "" {
			return nil, fmt.Errorf("magpie knows of no place %s reads a project's MCP servers from", a)
		}
		out = addOnce(out, id)
	}
	return out, nil
}

// defaultProjectServerAgents uses the project's existing MCP selections,
// or all agents with a project MCP file when none are selected.
func defaultProjectServerAgents(v *library.View, p *library.ProjectView) []string {
	var all []string
	for _, a := range v.Agents {
		if a.ProjectMCP != "" && !a.Gone {
			all = append(all, a.ID)
		}
	}
	var used []string
	for _, ids := range p.Servers {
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

// projectServerCmd handles magpie library project server.
func projectServerCmd(rest []string, usage func() error) error {
	if len(rest) == 0 {
		return usage()
	}
	verb, args := rest[0], rest[1:]
	if !slices.Contains([]string{"add", "rm", "remove", "agents", "list", "help", "-h", "--help"}, verb) {
		verb, args = "list", rest
	}
	switch verb {
	case "help", "-h", "--help":
		fmt.Print("  " + libraryProjectUsage)
		return nil
	case "list":
		asJSON := slices.Contains(args, "--json")
		args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" })
		if len(args) != 1 || strings.HasPrefix(args[0], "-") {
			return usage()
		}
		return listProjectServers(args[0], asJSON)
	}
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || verb == "agents" && len(args) != 3 {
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
	var names, agents []string
	switch verb {
	case "agents":
		if _, ok := p.Servers[args[1]]; !ok {
			return fmt.Errorf("%s has no server %s", dir, args[1])
		}
		if strings.HasPrefix(args[2], "-") {
			return usage()
		}
		if agents, err = projectServerAgents(v, args[2]); err != nil {
			return err
		}
		names = []string{args[1]}
	case "rm", "remove":
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "-") {
				return usage()
			}
			if _, ok := p.Servers[a]; !ok {
				return fmt.Errorf("%s has no server %s", dir, a)
			}
			names = addOnce(names, a)
		}
	default:
		given := false
		for _, a := range args[1:] {
			if s, ok := strings.CutPrefix(a, "agents="); ok {
				if agents, err = projectServerAgents(v, s); err != nil {
					return err
				}
				given = true
				continue
			}
			if strings.HasPrefix(a, "-") {
				return usage()
			}
			names = addOnce(names, a)
		}
		if !given {
			agents = defaultProjectServerAgents(v, p)
		}
		if len(agents) == 0 {
			return fmt.Errorf("no agent here reads a project's MCP servers: name them with agents=a,b…")
		}
	}
	if len(names) == 0 {
		return usage()
	}
	var res *library.Result
	for _, name := range names {
		res, err = library.ProjectServer(dir, name, agents)
		if err != nil {
			return err
		}
	}
	v, err = library.Read(res.Problems)
	if err != nil {
		return err
	}
	if p = projectView(v, dir); p == nil {
		return fmt.Errorf("%s isn't a project", dir)
	}
	if why := p.Problems[""]; why != "" {
		fmt.Println(amber.Render("!"), dir+":", why)
	}
	if len(agents) == 0 {
		fmt.Println(green.Render("✓"), strings.Join(names, ", "), "taken out of", dir)
		return nil
	}
	var bad []string
	for _, n := range names {
		key := "mcp:" + n
		if why := p.Problems[key]; why != "" {
			bad = append(bad, n)
			fmt.Println(amber.Render("!"), n, muted.Render("not placed:"), why)
			continue
		}
		fmt.Println(green.Render("✓"), n, "→", strings.Join(p.Servers[n], ", "))
	}
	if len(bad) > 0 {
		return fmt.Errorf("%s not placed in %s", strings.Join(bad, ", "), dir)
	}
	return nil
}

func listProjectServers(typed string, asJSON bool) error {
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
	have := p.Servers
	if asJSON {
		return printJSON(map[string]any{"dir": p.Dir, "name": p.Name, "servers": have, "items": projectServerItems(p)})
	}
	names := make([]string, 0, len(have))
	for n := range have {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Println(bold.Render(p.Name) + " " + muted.Render(p.Dir) + " " + muted.Render("servers"))
	if len(names) == 0 {
		fmt.Println(" ", muted.Render("no servers yet · magpie library project server add "+quoteArg(p.Dir)+" <server…>"))
	}
	for _, n := range names {
		fmt.Printf("  %s → %s\n", bold.Render(n), strings.Join(have[n], ", "))
	}
	if own := p.Own["servers"]; len(own) > 0 {
		fmt.Println(" ", muted.Render("the project's own, read-only:"))
		for _, r := range own {
			fmt.Printf("  %s %s\n", r.Name, muted.Render(r.Path))
		}
	}
	return nil
}

// projectServerItem is one row of a project's list, with where it comes from:
// source "magpie" for what magpie placed (agents says for whom), "project"
// for what the project's own files give (read-only, #7247).
type projectServerItem struct {
	Name        string   `json:"name"`
	Source      string   `json:"source"`
	Agents      []string `json:"agents,omitempty"`
	Agent       string   `json:"agent,omitempty"`
	Path        string   `json:"path,omitempty"`
	Transport   string   `json:"transport,omitempty"`
	Description string   `json:"description,omitempty"`
}

func projectServerItems(p *library.ProjectView) []projectServerItem {
	have := p.Servers
	names := make([]string, 0, len(have))
	for n := range have {
		names = append(names, n)
	}
	sort.Strings(names)
	out := []projectServerItem{}
	for _, n := range names {
		out = append(out, projectServerItem{Name: n, Source: "magpie", Agents: have[n]})
	}
	for _, r := range p.Own["servers"] {
		out = append(out, projectServerItem{Name: r.Name, Source: "project", Agent: r.Agent, Path: r.Path, Transport: r.Transport, Description: r.Description})
	}
	return out
}
