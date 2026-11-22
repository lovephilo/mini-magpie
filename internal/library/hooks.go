package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Hooks are kept in the Library and carried in backups.

// Hook is a command the agents ticked for it run at Event.
type Hook struct {
	Name   string `json:"name"`
	Bundle string `json:"bundle,omitempty"` // the plugin it came with (plugin.go)
	// Description says what the hook is for, in any language (#2011):
	// the name is letters, digits, - and _, which says little to someone
	// who reads Chinese. Only the library keeps it; no agent is given it.
	Description string `json:"description,omitempty"`
	// Event is a portable event (HookEvents), or an agent's own,
	// "<agent>:<Event>" as that agent names it
	Event string `json:"event"`
	// Matcher narrows a tool event to some tools: for a portable event
	// "shell" or "edit" (each agent's own tool names for them), for an
	// agent's own event the agent's own matcher; "" is every tool. A
	// session-start hook is narrowed to the starts it runs at instead
	// (#5604): one or more of HookStarts joined by "|", "compact"
	Matcher string   `json:"matcher,omitempty"`
	Command string   `json:"command"`
	Timeout int      `json:"timeout,omitempty"` // seconds; 0 is the agent's own
	Agents  []string `json:"agents"`
}

// HookEntry is one entry magpie wrote into an agent's hooks: the hook it
// is of, the agent's event it is under, and the entry exactly as written.
type HookEntry struct {
	Name  string          `json:"name"`
	Event string          `json:"event"`
	Entry json.RawMessage `json:"entry"`
}

// HookEvents are the portable events, in the order the page offers them.
var HookEvents = []string{"turn-end", "after-tool", "before-tool", "prompt", "session-start"}

// HookTools are the kinds of tools a portable tool event can be narrowed to.
var HookTools = []string{"shell", "edit"}

var toolEvents = []string{"after-tool", "before-tool"}

// HookStarts are the starts a portable session-start hook can be narrowed
// to (#5604, NEKO-CwC), in Claude Code's words for them (its SessionStart
// source): a new session, one resumed, one after /clear, one after its
// context was compacted, and a forked one.
var HookStarts = []string{"startup", "resume", "clear", "compact", "fork"}

// startSet is a session-start matcher's starts, in HookStarts' order, or
// why it names none: a start it doesn't know, or one named twice.
func startSet(m string) ([]string, error) {
	parts := strings.Split(m, "|")
	for i, p := range parts {
		if !slices.Contains(HookStarts, p) || slices.Contains(parts[:i], p) {
			return nil, fmt.Errorf("session-start can't be narrowed to %s", m)
		}
	}
	return slices.DeleteFunc(slices.Clone(HookStarts), func(s string) bool { return !slices.Contains(parts, s) }), nil
}

// maxHookDescription is how long a hook's description can be, in
// characters: a line that says what it is for, not a document.
const maxHookDescription = 200

func (h *Hook) check() error {
	if err := checkName("hook", h.Name); err != nil {
		return err
	}
	if strings.TrimSpace(h.Command) == "" {
		return errors.New("a hook needs a command to run")
	}
	if utf8.RuneCountInString(h.Description) > maxHookDescription {
		return fmt.Errorf("a hook's description is at most %d characters", maxHookDescription)
	}
	if h.Timeout < 0 || h.Timeout > 86400 {
		return errors.New("a hook's timeout is between 0 (the agent's own) and 86400 seconds")
	}
	if a, ev, ok := strings.Cut(h.Event, ":"); ok {
		if checkAgent(a) != nil || ev == "" {
			return fmt.Errorf("no event called %s", h.Event)
		}
		for _, x := range h.Agents {
			if x != a {
				return fmt.Errorf("%s is %s's own event: only it can be given this hook", ev, a)
			}
		}
		return nil
	}
	if !slices.Contains(HookEvents, h.Event) {
		return fmt.Errorf("no event called %s", h.Event)
	}
	if h.Matcher != "" && h.Event == "session-start" {
		_, err := startSet(h.Matcher)
		return err
	}
	if h.Matcher != "" && (!slices.Contains(toolEvents, h.Event) || !slices.Contains(HookTools, h.Matcher)) {
		return fmt.Errorf("%s can't be narrowed to %s", h.Event, h.Matcher)
	}
	return nil
}

func (l *Library) hook(name string) *Hook {
	for _, h := range l.Hooks {
		if h.Name == name {
			return h
		}
	}
	return nil
}

// ---- changes ---------------------------------------------------------------

// SaveHook adds or replaces a hook in the Library.
func SaveHook(old string, h Hook) (*Result, error) {
	h.Description = strings.Join(strings.Fields(h.Description), " ")
	if err := h.check(); err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		if h.Name != old && l.hook(h.Name) != nil {
			return fmt.Errorf("the library already has a hook called %s", h.Name)
		}
		if old != "" {
			i := slices.IndexFunc(l.Hooks, func(x *Hook) bool { return x.Name == old })
			if i < 0 {
				return fmt.Errorf("no hook called %s", old)
			}
			l.Hooks = slices.Delete(l.Hooks, i, i+1)
			if old != h.Name {
				for _, p := range l.Projects {
					if a, ok := p.Hooks[old]; ok {
						delete(p.Hooks, old)
						p.Hooks[h.Name] = a
					}
				}
			}
		}
		h.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(h.Agents))))
		l.Hooks = append(l.Hooks, &h)
		return nil
	})
}

// HookAgents sets which agents get a hook.
func HookAgents(name string, agents []string) (*Result, error) {
	return change(func(l *Library) error {
		h := l.hook(name)
		if h == nil {
			return fmt.Errorf("no hook called %s", name)
		}
		c := *h
		c.Agents = agents
		if err := c.check(); err != nil {
			return err
		}
		h.Agents = orNone(slices.Compact(slices.Sorted(slices.Values(agents))))
		return nil
	})
}

// SomeHooksAgents removes stored agent selections from the named hooks.
func SomeHooksAgents(names, agents []string, on bool) (*Result, error) {
	if len(names) == 0 {
		return nil, errors.New("no hooks to give the agents")
	}
	if len(agents) == 0 {
		return nil, errors.New("no agents to give the hooks to")
	}
	return change(func(l *Library) error {
		for _, name := range names {
			if l.hook(name) == nil {
				return fmt.Errorf("no hook called %s", name)
			}
		}
		if on {
			return nil
		}
		for _, h := range l.Hooks {
			if !slices.Contains(names, h.Name) {
				continue
			}
			list := slices.Clone(h.Agents)
			for _, a := range agents {
				list = set(list, a, false)
			}
			h.Agents = orNone(list)
		}
		return nil
	})
}

// RemoveHooks takes the named hooks out of the Library and its projects.
func RemoveHooks(names []string) (*Result, error) {
	if len(names) == 0 {
		return nil, errors.New("no hooks to remove")
	}
	names = slices.Compact(slices.Sorted(slices.Values(names)))
	var failed []Problem
	res, err := change(func(l *Library) error {
		failed = nil
		for _, name := range names {
			if l.hook(name) == nil {
				failed = append(failed, Problem{What: "hook:" + name, Error: "no hook called " + name})
			}
		}
		if len(failed) == len(names) {
			return errors.New(failed[0].Error)
		}
		l.Hooks = slices.DeleteFunc(l.Hooks, func(h *Hook) bool { return slices.Contains(names, h.Name) })
		l.dropProjectHooks(names)
		return nil
	})
	if res != nil {
		res.Unremoved = failed
	}
	return res, err
}

// ---- the page --------------------------------------------------------------

// HookView is a library hook, and what each agent makes of it.
type HookView struct {
	*Hook
	// Native is what each agent it can go to calls its event
	Native map[string]string `json:"native,omitempty"`
	// Problems are the agents it couldn't be given to, and why
	Problems map[string]string `json:"problems,omitempty"`
}

// HookAgentView is an agent the Hooks tab lists.
type HookAgentView struct {
	ID string `json:"id"`
	// File is where its hooks are; No is why magpie can't give it any
	File string `json:"file,omitempty"`
	No   string `json:"no,omitempty"`
	// Off: it has every hook turned off in its settings
	Off bool `json:"off,omitempty"`
	// Events are its own events, for a hook of its alone
	Events []string `json:"events,omitempty"`
	// Starts are the session-start matchers it can be given (#5604);
	// StartSources the starts it has, to say why it can't be given another
	Starts       []string `json:"starts,omitempty"`
	StartSources []string `json:"startSources,omitempty"`
}

// hooksView reports the definitions kept in the Library.
func (l *Library) hooksView(of func(string) map[string]string) ([]HookView, []HookAgentView) {
	hooks := []HookView{}
	for _, h := range l.Hooks {
		c := *h
		c.Agents = orNone(c.Agents)
		hooks = append(hooks, HookView{Hook: &c, Problems: of("hook:" + h.Name)})
	}
	return hooks, []HookAgentView{}
}
