package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// Slash commands are saved as Markdown prompts in Pi's prompts folder.
// Applied.Commands records their hashes so magpie can tell its own files
// from the user's files.

// Command is a slash command the agents ticked for it are given.
type Command struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Agents      []string `json:"agents"`
	// Taken are, by agent, the agent's own files it was imported from
	// (command_import.go): this computer's, never carried or shown
	Taken map[string]*TakenFile `json:"taken,omitempty"`
}

// commandNameRe validates a slash command's file name.
var commandNameRe = lazyre.New(`^[a-z0-9](?:[a-z0-9_-]{0,62}[a-z0-9])?$`)

const (
	maxCommandDescription = 1000
	maxCommandPrompt      = 100_000
)

// CommandAgents are the agents a slash command can be given, in the order
// the page lists them.
var CommandAgents = []string{"pi"}

const commandExt = ".md"

func commandDir(t *Target) string {
	if t.Agent.Plugin == "" && t.Agent.ID == "pi" {
		return filepath.Join(t.Agent.Dir, "prompts")
	}
	return ""
}

func renderCommand(c *Command) []byte {
	if c.Description == "" {
		return []byte(strings.TrimRight(c.Prompt, "\n") + "\n")
	}
	return frontmatter([][2]string{{"description", yamlStr(c.Description)}}, c.Prompt)
}

func (c *Command) check() error {
	if !commandNameRe.MatchString(c.Name) {
		return fmt.Errorf("slash command name %q: use lowercase letters, digits, - and _, at most 64, not starting or ending with - or _", c.Name)
	}
	if utf8.RuneCountInString(c.Description) > maxCommandDescription {
		return fmt.Errorf("a slash command's description is at most %d characters", maxCommandDescription)
	}
	if strings.TrimSpace(c.Prompt) == "" {
		return errors.New("a slash command needs a prompt")
	}
	if len(c.Prompt) > maxCommandPrompt {
		return fmt.Errorf("a slash command's prompt is at most %d bytes", maxCommandPrompt)
	}
	for _, a := range c.Agents {
		if base, _, _ := strings.Cut(a, "@wsl:"); !slices.Contains(CommandAgents, base) {
			return fmt.Errorf("%s can't be given slash commands", a)
		}
	}
	return nil
}

func (l *Library) command(name string) *Command {
	for _, c := range l.Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (l *Library) syncCommands(t *Target, b *backups, res *Result) {
	dir := commandDir(t)
	if dir == "" {
		return
	}
	id := t.Agent.ID
	a := l.applied(id)
	var want []*Command
	for _, c := range l.Commands {
		if slices.Contains(c.Agents, id) {
			want = append(want, c)
		}
	}
	if len(a.Commands) == 0 && len(want) == 0 {
		return
	}
	var files []ownFile
	for _, c := range want {
		path := filepath.Join(dir, c.Name+commandExt)
		files = append(files, ownFile{name: c.Name, path: path, body: func() []byte {
			if k := c.Taken[id]; k != nil && k.Path == path && k.Hash == commandHash(c.Description, c.Prompt) {
				return []byte(k.Body)
			}
			return renderCommand(c)
		}})
	}
	// a stub recorded by the former router command writer is
	// magpie's to write over: the library's command takes its place
	had := a.Commands
	for _, f := range files {
		if i := slices.IndexFunc(a.RouterCommands, func(r SubagentFile) bool { return r.Path == f.path }); i >= 0 {
			had = append(slices.Clip(had), a.RouterCommands[i])
			a.RouterCommands = slices.Delete(a.RouterCommands, i, i+1)
		}
	}
	a.Commands = syncOwnFiles(t, "command", had, files, b, res)
}

// ---- changes ---------------------------------------------------------------

// SaveCommand adds a slash command, or replaces the one called old
// (renaming it: the files magpie wrote by the old name go).
func SaveCommand(old string, c Command) (*Result, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Description = strings.Join(strings.Fields(c.Description), " ")
	c.Prompt = strings.TrimRight(strings.ReplaceAll(c.Prompt, "\r\n", "\n"), " \n\t")
	if err := c.check(); err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		if c.Name != old && l.command(c.Name) != nil {
			return fmt.Errorf("the library already has a slash command called %s", c.Name)
		}
		c.Taken = nil
		if old != "" {
			i := slices.IndexFunc(l.Commands, func(x *Command) bool { return x.Name == old })
			if i < 0 {
				return fmt.Errorf("no slash command called %s", old)
			}
			if c.Name == old {
				// the files it was imported from stay where they are,
				// as they were while it says what it did
				c.Taken = l.Commands[i].Taken
			}
			l.Commands = slices.Delete(l.Commands, i, i+1)
		}
		c.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(c.Agents))))
		l.Commands = append(l.Commands, &c)
		return nil
	})
}

// CommandAgentsSet sets which agents get a slash command.
func CommandAgentsSet(name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		c := l.command(name)
		if c == nil {
			return fmt.Errorf("no slash command called %s", name)
		}
		x := *c
		x.Agents = agents
		if err := x.check(); err != nil {
			return err
		}
		c.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(agents))))
		return nil
	})
}

// RemoveCommands takes the slash commands named out of the library, and
// the files magpie wrote of them, still as it wrote them, out of every
// agent.
func RemoveCommands(names []string) (*Result, error) {
	if len(names) == 0 {
		return nil, errors.New("no slash commands to remove")
	}
	return change(func(l *Library) error {
		for _, n := range names {
			if l.command(n) == nil {
				return fmt.Errorf("no slash command called %s", n)
			}
		}
		l.Commands = slices.DeleteFunc(l.Commands, func(c *Command) bool { return slices.Contains(names, c.Name) })
		return nil
	})
}

// ---- the page --------------------------------------------------------------

// CommandView is a library slash command, and where each agent has it.
type CommandView struct {
	*Command
	// Files are, for each agent it was written to, the file
	Files map[string]string `json:"files,omitempty"`
	// Problems are the agents it couldn't be given to, and why
	Problems map[string]string `json:"problems,omitempty"`
}

// CommandAgentView is an agent the Slash commands tab lists.
type CommandAgentView struct {
	ID string `json:"id"`
	// Dir is where its commands are; No is why magpie can't give it any
	Dir string `json:"dir,omitempty"`
	No  string `json:"no,omitempty"`
	// Args: it takes $1, $2…; one without takes only $ARGUMENTS
	Args bool `json:"args,omitempty"`
}

// commandsView reports slash commands and the local targets that can take them.
func (l *Library) commandsView(targets []*Target, of func(string) map[string]string) ([]CommandView, []CommandAgentView) {
	agents := []CommandAgentView{}
	for _, t := range targets {
		if dir := commandDir(t); dir != "" {
			agents = append(agents, CommandAgentView{ID: t.Agent.ID, Dir: dir, Args: true})
		}
	}
	views := []CommandView{}
	for _, c := range l.Commands {
		x := *c
		x.Agents, x.Taken = orNone(x.Agents), nil
		cv := CommandView{Command: &x, Problems: of("command:" + c.Name)}
		for id, a := range l.Applied {
			for _, f := range a.Commands {
				if f.Name == c.Name && slices.Contains(c.Agents, id) {
					if cv.Files == nil {
						cv.Files = map[string]string{}
					}
					cv.Files[id] = f.Path
				}
			}
		}
		views = append(views, cv)
	}
	return views, agents
}
