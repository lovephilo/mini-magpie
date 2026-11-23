package library

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
)

// noLibrary records why a built-in agent has no Library target.
var noLibrary = map[string]string{}

func TestEveryAgentInLibrary(t *testing.T) {
	sandbox(t)
	for _, a := range agent.All() {
		if a.Plugin != "" {
			continue // A plugin supplies its own Library places.
		}
		why, listed := noLibrary[a.ID]
		tg := targetOf(a)
		switch {
		case tg == nil && !listed:
			t.Errorf("%s (%s): no place in the Library; give it a target in targetOf, or a reason in noLibrary", a.ID, a.Name)
		case tg != nil && listed:
			t.Errorf("%s: in noLibrary (%q) but has a target", a.ID, why)
		case tg != nil && tg.Skills == "" && tg.MCP == nil && tg.Instructions == "":
			t.Errorf("%s: a target with nothing in it", a.ID)
		}
	}
}
