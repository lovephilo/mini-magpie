package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// Read a user's Markdown prompts from Pi's prompts folder. An imported
// prompt keeps its original bytes for as long as its text is unchanged.
// Pi's $@ is shown in the Library as $ARGUMENTS.
//
// An imported command keeps each file it came from as it was (Taken):
// while the command says what it did then, that file is what magpie
// writes for that agent, byte for byte, so the sync takes the user's own
// file as magpie's (syncOwnFiles) and nothing is written or doubled. An
// edit here writes the command in the agent's shape at the same place.

// TakenFile is an agent's own file a command was imported from.
type TakenFile struct {
	Path string `json:"path"`
	// Body is the file as it was
	Body string `json:"body"`
	// Hash is of the description and prompt read from it
	Hash string `json:"hash"`
}

// CommandProbe is the slash commands found in the agents.
type CommandProbe struct {
	Candidates []CommandCandidate `json:"candidates"`
	// Left are the files that can't be a command of the library's, with why
	Left []SubagentLeft `json:"left,omitempty"`
}

// CommandCandidate is one command found, in one agent or several.
type CommandCandidate struct {
	// Path is its first file's, which names it to the import
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	// Agents are those it was found in, each with its file
	Agents []string          `json:"agents"`
	Files  map[string]string `json:"files"`
	// State is, against the library: "" a new one, "same" the library
	// has it saying the same (the import gives it to these agents too),
	// "taken" the library has another command by the name (not pickable)
	State string `json:"state,omitempty"`
	// Clash: another one found by this name says something else
	Clash bool `json:"clash,omitempty"`
	files map[string]*TakenFile
}

// CommandsImported is what an import did, by name.
type CommandsImported struct {
	Added []string `json:"added,omitempty"`
	// Joined are the library's own commands the agents were added to
	Joined []string `json:"joined,omitempty"`
}

const maxCommandFile = 1 << 20

// commandHash is what a command says.
func commandHash(description, prompt string) string {
	h := sha256.Sum256([]byte(description + "\x00" + prompt))
	return hex.EncodeToString(h[:8])
}

// piAllRe is Pi's $@, every word typed in; ${@:…} is left as Pi's own
var piAllRe = lazyre.New(`\$@`)

// readCommandAt is the command in one of an agent's files; nil with no
// why for a file that isn't one.
func readCommandAt(id, f string) (*Command, string, []byte) {
	fi, err := os.Stat(f)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, "", nil
	}
	if fi.Size() > maxCommandFile {
		return nil, "the file is over 1 MB", nil
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err.Error(), nil
	}
	name := strings.TrimSuffix(filepath.Base(f), commandExt)
	if !commandNameRe.MatchString(name) {
		return nil, "magpie names a command with lowercase letters, digits, - and _ only", nil
	}
	front, prompt := splitFront(b)
	desc := strings.Join(strings.Fields(plStr(front["description"])), " ")
	if utf8.RuneCountInString(desc) > maxCommandDescription {
		desc = string([]rune(desc)[:maxCommandDescription-1]) + "…"
	}
	// as SaveCommand keeps a prompt, for an unchanged save to keep it
	prompt = strings.ReplaceAll(prompt, "\r\n", "\n")
	prompt = strings.TrimRight(strings.TrimLeft(piAllRe.ReplaceAllString(prompt, "$$ARGUMENTS"), "\n"), " \n\t")
	c := &Command{Name: name, Description: desc, Prompt: prompt, Agents: []string{id}}
	if err := c.check(); err != nil {
		return nil, err.Error(), nil
	}
	return c, "", b
}

// findCommands reads the agents' own slash commands, against l.
func (l *Library) findCommands(targets []*Target) *CommandProbe {
	p := &CommandProbe{Candidates: []CommandCandidate{}}
	type found struct {
		c    *Command
		id   string
		path string
		body []byte
	}
	var all []found
	for _, t := range targets {
		dir := commandDir(t)
		if dir == "" {
			continue
		}
		id := t.Agent.ID
		var mine []SubagentFile
		if a := l.Applied[id]; a != nil {
			mine = slices.Concat(a.Commands, a.RouterCommands)
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), commandExt) {
				continue
			}
			f := filepath.Join(dir, e.Name())
			c, why, b := readCommandAt(id, f)
			if c == nil {
				if why != "" {
					p.Left = append(p.Left, SubagentLeft{Path: f, Error: why})
				}
				continue
			}
			if slices.ContainsFunc(mine, func(m SubagentFile) bool { return m.Path == f && m.Hash == subagentHash(b) }) {
				continue
			}
			all = append(all, found{c, id, f, b})
		}
	}
	// one candidate for each name and what it says, in the order the
	// page lists the agents
	order := func(id string) int { return slices.Index(CommandAgents, id) }
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].c.Name != all[j].c.Name {
			return all[i].c.Name < all[j].c.Name
		}
		if order(all[i].id) != order(all[j].id) {
			return order(all[i].id) < order(all[j].id)
		}
		return all[i].path < all[j].path
	})
	for _, f := range all {
		h := commandHash(f.c.Description, f.c.Prompt)
		i := slices.IndexFunc(p.Candidates, func(x CommandCandidate) bool {
			return x.Name == f.c.Name && commandHash(x.Description, x.Prompt) == h
		})
		if i >= 0 && p.Candidates[i].files[f.id] != nil {
			continue
		}
		if i < 0 {
			p.Candidates = append(p.Candidates, CommandCandidate{Path: f.path, Name: f.c.Name, Description: f.c.Description, Prompt: f.c.Prompt,
				Agents: []string{}, Files: map[string]string{}, files: map[string]*TakenFile{}})
			i = len(p.Candidates) - 1
		}
		x := &p.Candidates[i]
		x.Agents = append(x.Agents, f.id)
		x.Files[f.id] = f.path
		x.files[f.id] = &TakenFile{Path: f.path, Body: string(f.body), Hash: h}
	}
	for i := range p.Candidates {
		x := &p.Candidates[i]
		for j := range p.Candidates {
			if i != j && p.Candidates[j].Name == x.Name {
				x.Clash = true
			}
		}
		if c := l.command(x.Name); c != nil {
			x.State = "taken"
			if commandHash(c.Description, c.Prompt) == commandHash(x.Description, x.Prompt) {
				x.State = "same"
			}
		}
	}
	sort.Slice(p.Left, func(i, j int) bool { return p.Left[i].Path < p.Left[j].Path })
	return p
}

// ProbeCommands is the slash commands the agents here have of their own;
// nothing is written.
func ProbeCommands() (*CommandProbe, error) {
	l, err := loadLocked()
	if err != nil {
		return nil, err
	}
	return l.findCommands(Targets()), nil
}

// ImportCommands takes the commands found at those paths (each one's
// first file, as ProbeCommands lists it) into the library, for the agents
// they were found in.
func ImportCommands(paths []string) (*Result, error) {
	if len(paths) == 0 {
		return nil, errors.New("no slash commands to import")
	}
	done := &CommandsImported{}
	res, err := change(func(l *Library) error {
		*done = CommandsImported{}
		p := l.findCommands(Targets())
		var picked []*CommandCandidate
		for _, want := range paths {
			i := slices.IndexFunc(p.Candidates, func(c CommandCandidate) bool { return c.Path == want })
			if i < 0 {
				return fmt.Errorf("no slash command at %s any more", want)
			}
			x := &p.Candidates[i]
			if x.State == "taken" {
				return fmt.Errorf("the library has another slash command called %s", x.Name)
			}
			if slices.ContainsFunc(picked, func(y *CommandCandidate) bool { return y.Name == x.Name }) {
				return fmt.Errorf("two different slash commands called %s: pick one", x.Name)
			}
			picked = append(picked, x)
		}
		for _, x := range picked {
			c := l.command(x.Name)
			if c == nil {
				c = &Command{Name: x.Name, Description: x.Description, Prompt: x.Prompt, Agents: []string{}}
				l.Commands = append(l.Commands, c)
				done.Added = append(done.Added, x.Name)
			} else {
				done.Joined = append(done.Joined, x.Name)
			}
			if c.Taken == nil {
				c.Taken = map[string]*TakenFile{}
			}
			for id, f := range x.files {
				c.Taken[id] = f
			}
			c.Agents = slices.Compact(slices.Sorted(slices.Values(append(c.Agents, x.Agents...))))
		}
		return nil
	})
	if res != nil {
		res.Commands = done
	}
	return res, err
}
