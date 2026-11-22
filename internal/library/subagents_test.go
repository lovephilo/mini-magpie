package library

import "testing"

var reviewer = Subagent{
	Name:        "reviewer",
	Description: "Reviews a diff: \"bugs\" only.\n  Use after edits.",
	Prompt:      "You review code.\r\n\r\nReport bugs only.\n\n",
	MCP:         []string{"github", "gone"},
	Skills:      []string{"tdd", "gone"},
}

func TestSubagentCheck(t *testing.T) {
	sandbox(t)
	for _, s := range []Subagent{
		{Name: "Reviewer", Description: "d", Prompt: "p"},
		{Name: "r", Description: "d", Prompt: "p"},
		{Name: "-r-", Description: "d", Prompt: "p"},
		{Name: "default", Description: "d", Prompt: "p"},
		{Name: "rev", Description: " ", Prompt: "p"},
		{Name: "rev", Description: "d", Prompt: " \n"},
		{Name: "rev", Description: "d", Prompt: "p", Agents: []string{"crush"}},
	} {
		if _, err := SaveSubagent("", s); err == nil {
			t.Errorf("%+v saved", s)
		}
	}
}
