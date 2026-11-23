package profile

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// A profile's details list a known agent before saved agents missing here.
// Library assignments and legacy selections stay visible, with keys hidden.
func TestDetails(t *testing.T) {
	sandbox(t)
	p := Profile{
		Fields: map[string]string{
			"pi.effort":     "high",
			"pi.model":      "magpie/acme/m1",
			"claude.model":  "opus",
			"claude.sonnet": "magpie/a/s",
			"gone.model":    "m",
			"gone.apiKey":   "plain-looking",
			"pi.extra":      "sk-live-abcdef",
			"claude.custom": strings.Repeat("a1B2", 10),
		},
		Library: &library.Setup{
			MCP:    map[string][]string{"github": {"claude", "pi"}, "off": {}},
			Skills: map[string][]string{"review": {"claude"}},
			Instructions: library.SetupInstructions{
				Shared: "be brief", Agents: []string{"pi"},
			},
		},
	}
	gs := Details(p)
	var ids []string
	for _, g := range gs {
		ids = append(ids, g.ID)
	}
	if !slices.Equal(ids, []string{"pi", "claude", "gone"}) {
		t.Fatalf("groups %v, want Pi followed by legacy agents in ID order", ids)
	}
	pi, claude, gone := gs[0], gs[1], gs[2]
	if pi.Name != "Pi" || claude.Name != "claude" || gone.Name != "gone" {
		t.Errorf("names %q %q %q", pi.Name, claude.Name, gone.Name)
	}

	item := func(g Group, key string) (Item, bool) {
		for _, it := range g.Fields {
			if it.Key == key {
				return it, true
			}
		}
		return Item{}, false
	}
	if it, _ := item(pi, "model"); it.Value != "magpie/acme/m1" || it.Label != "model" {
		t.Errorf("Pi model %+v", it)
	}
	if it, _ := item(pi, "effort"); it.Value != "high" || it.Label != "thinking" || pi.Fields[0].Key != "model" {
		t.Errorf("Pi fields: %+v", pi.Fields)
	}
	if it, _ := item(claude, "sonnet"); it.Value != "magpie/a/s" {
		t.Errorf("legacy Sonnet selection: %+v", it)
	}
	for _, c := range []struct {
		g   Group
		key string
	}{{pi, "extra"}, {claude, "custom"}, {gone, "apiKey"}} {
		it, ok := item(c.g, c.key)
		if !ok || !it.Hidden || it.Value != "" {
			t.Errorf("%s.%s must be there, hidden and empty: %+v", c.g.ID, c.key, it)
		}
	}

	if !slices.Equal(claude.Servers, []string{"github"}) || !slices.Equal(claude.Skills, []string{"review"}) || claude.Instructions {
		t.Errorf("claude's library %+v", claude)
	}
	if !slices.Equal(pi.Servers, []string{"github"}) || len(pi.Skills) != 0 || !pi.Instructions {
		t.Errorf("pi's library %+v", pi)
	}

	b, _ := json.Marshal(gs)
	for _, s := range []string{"sk-live", "a1B2a1B2", "plain-looking", "be brief"} {
		if strings.Contains(string(b), s) {
			t.Errorf("details carry %q: %s", s, b)
		}
	}
}
