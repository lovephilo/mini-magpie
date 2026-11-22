package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandsLeaveTheUsersFiles(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, ".pi", "agent", "prompts")
	mine := filepath.Join(dir, "mine.md")
	write(t, mine, "My own prompt.\n")
	c := Command{Prompt: "The library's prompt.", Agents: []string{"pi"}}
	for _, name := range []string{"mine", "review"} {
		c.Name = name
		res, err := SaveCommand("", c)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Problems) != 1 || res.Problems[0].Agent != "pi" || res.Problems[0].What != "command:mine" {
			t.Fatalf("saving %s: unexpected problems %+v", name, res.Problems)
		}
		if got := read(t, mine); got != "My own prompt.\n" {
			t.Fatalf("saving %s changed the user's prompt: %q", name, got)
		}
	}
	path := filepath.Join(dir, "review.md")
	if got := read(t, path); got != "The library's prompt.\n" {
		t.Fatalf("review.md: %q", got)
	}
	write(t, path, "Edited in Pi.\n")
	ok(t)(RemoveCommands([]string{"review", "mine"}))
	if read(t, path) != "Edited in Pi.\n" || read(t, mine) != "My own prompt.\n" {
		t.Fatal("removing the commands changed the user's prompts")
	}
}

func TestCommandCheck(t *testing.T) {
	sandbox(t)
	for _, c := range []Command{
		{Name: "", Prompt: "x"},
		{Name: "Review", Prompt: "x"},
		{Name: "-review", Prompt: "x"},
		{Name: "re/view", Prompt: "x"},
		{Name: "re:view", Prompt: "x"},
		{Name: strings.Repeat("a", 65), Prompt: "x"},
		{Name: "review", Prompt: "  \n"},
		{Name: "review", Prompt: "x", Agents: []string{"cursor"}},
		{Name: "review", Prompt: "x", Description: strings.Repeat("字", maxCommandDescription+1)},
	} {
		if _, err := SaveCommand("", c); err == nil {
			t.Errorf("%+v was taken", c)
		}
	}
	for _, n := range []string{"r", "pr_review", "fix-2"} {
		if _, err := SaveCommand("", Command{Name: n, Prompt: "x"}); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	if _, err := SaveCommand("", Command{Name: "r", Prompt: "y"}); err == nil {
		t.Error("a second command called r")
	}
}

// Carried to another computer (a backup, WebDAV sync), the commands come
// along; a bundle from a magpie before them keeps this computer's.
func TestCommandsCarried(t *testing.T) {
	h := sandbox(t)
	ok(t)(SaveCommand("", Command{Name: "review", Description: "d", Prompt: "Review $ARGUMENTS.", Agents: []string{"pi"}}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if b.Commands == nil || len(*b.Commands) != 1 || (*b.Commands)[0].Name != "review" {
		t.Fatalf("collected: %+v", b.Commands)
	}
	old := *b
	old.Commands = nil
	ok(t)(RemoveCommands([]string{"review"}))
	ok(t)(SaveCommand("", Command{Name: "here", Prompt: "x", Agents: []string{"pi"}}))
	if _, err := Put(&old); err != nil {
		t.Fatal(err)
	}
	l, _ := load()
	if len(l.Commands) != 1 || l.Commands[0].Name != "here" {
		t.Errorf("an older bundle took this computer's commands: %+v", l.Commands)
	}
	if _, err := Put(b); err != nil {
		t.Fatal(err)
	}
	l, _ = load()
	if len(l.Commands) != 1 || l.Commands[0].Name != "review" {
		t.Errorf("after put: %+v", l.Commands)
	}
	if got := read(t, filepath.Join(h, ".pi/agent/prompts/review.md")); got != "---\ndescription: \"d\"\n---\n\nReview $ARGUMENTS.\n" {
		t.Errorf("Pi's file after put: %q", got)
	}
	if _, err := os.Stat(filepath.Join(h, ".pi/agent/prompts/here.md")); !os.IsNotExist(err) {
		t.Errorf("here.md stayed: %v", err)
	}
}
