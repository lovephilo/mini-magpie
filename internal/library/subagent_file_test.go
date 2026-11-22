package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func subagentViewOf(t *testing.T, name string) SubagentView {
	t.Helper()
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Subagents {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no %s in the view", name)
	return SubagentView{}
}

// Each subagent is kept in a file of its own on this computer. Edits
// made there reach the library, and edits made on the page are written there.
func TestSubagentFileFollowed(t *testing.T) {
	sandbox(t)
	s := Subagent{Name: "reviewer", Description: "Reviews a diff.", Prompt: "You review code."}
	ok(t)(SaveSubagent("", s))
	f := filepath.Join(Dir(), "subagents/reviewer.md")
	if got := read(t, f); got != "---\nname: \"reviewer\"\ndescription: \"Reviews a diff.\"\n---\n\nYou review code.\n" {
		t.Fatalf("its file: %q", got)
	}
	if v := subagentViewOf(t, "reviewer"); v.Path != f || v.FileError != "" || v.FileHash != "" {
		t.Errorf("view: path %q error %q hash %q", v.Path, v.FileError, v.FileHash)
	}

	// Take in an edit without rewriting the user's Markdown.
	write(t, f, "---\nname: reviewer\ndescription: Reviews a diff for bugs.\nmodel: gpt-5.5\nskills: tdd, lint\n---\n\nYou review code.\n\nReport bugs only.\n")
	ok(t)(Sync())
	got := loaded(t).subagent("reviewer")
	if got == nil || got.Description != "Reviews a diff for bugs." || got.Prompt != "You review code.\n\nReport bugs only." || got.Model != "gpt-5.5" || strings.Join(got.Skills, ",") != "lint,tdd" {
		t.Errorf("the library after the edit: %+v", got)
	}
	// the user's own words stay as they wrote them
	if !strings.Contains(read(t, f), "skills: tdd, lint") {
		t.Error("the edited file was written over")
	}

	// a change on the page is written there
	s.Prompt = "Be brief."
	ok(t)(SaveSubagent("reviewer", s))
	if got := read(t, f); !strings.HasSuffix(got, "---\n\nBe brief.\n") {
		t.Errorf("its file after a save: %q", got)
	}

	// renamed: the old file goes with the old name
	s.Name = "checker"
	ok(t)(SaveSubagent("reviewer", s))
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Errorf("reviewer.md after the rename: %v", err)
	}
	g := filepath.Join(Dir(), "subagents/checker.md")
	if !strings.Contains(read(t, g), "name: \"checker\"") {
		t.Errorf("checker.md: %q", read(t, g))
	}
	ok(t)(RemoveSubagents([]string{"checker"}))
	if _, err := os.Stat(g); !os.IsNotExist(err) {
		t.Errorf("checker.md after remove: %v", err)
	}
}

// The library keeps the last readable definition and reports an invalid
// file on the page. It takes in the file again once the user fixes it.
func TestSubagentFileUnreadable(t *testing.T) {
	sandbox(t)
	s := Subagent{Name: "reviewer", Description: "Reviews.", Prompt: "Review."}
	ok(t)(SaveSubagent("", s))
	f := filepath.Join(Dir(), "subagents/reviewer.md")
	for _, bad := range []string{
		"Just a prompt, no front matter.\n",
		"---\nname: other\ndescription: x\n---\n\nhi\n",
		"---\ndescription: Reviews.\n---\n\n   \n",
	} {
		write(t, f, bad)
		ok(t)(Sync())
		if read(t, f) != bad {
			t.Errorf("%q was written over", bad)
		}
		if v := subagentViewOf(t, "reviewer"); !strings.Contains(v.FileError, f) || v.Prompt != s.Prompt || v.Description != s.Description {
			t.Errorf("view on %q: %+v", bad, v)
		}
		// Editing the definition on the page also leaves the file alone.
		s.Description = "Edited in the Library."
		ok(t)(SaveSubagent("reviewer", s))
		if read(t, f) != bad {
			t.Errorf("%q was written over by a change", bad)
		}
	}
	write(t, f, "---\ndescription: Reviews.\n---\n\nReview twice.\n")
	ok(t)(Sync())
	if v := subagentViewOf(t, "reviewer"); v.Prompt != "Review twice." || v.FileError != "" {
		t.Errorf("definition after the file was fixed: %+v", v)
	}
	// a file the user deleted comes back
	os.Remove(f)
	ok(t)(Sync())
	if !strings.Contains(read(t, f), "Review twice.") {
		t.Errorf("not written again: %q", read(t, f))
	}
	// one edited and not taken in stays when the subagent goes
	write(t, f, "mine")
	ok(t)(RemoveSubagents([]string{"reviewer"}))
	if read(t, f) != "mine" {
		t.Error("an edited file went with the subagent")
	}
}

// Kept in a file of the user's own, in a repository say: one there
// already is what the subagent says; one not there yet is written. It
// stays when the subagent goes.
func TestSubagentOwnFile(t *testing.T) {
	h := sandbox(t)
	mine := filepath.Join(h, "repo/agents/reviewer.md")
	write(t, mine, "---\nname: reviewer\ndescription: From the repo.\n---\n\nThe repo's prompt.\n")
	s := Subagent{Name: "reviewer", Description: "Typed.", Prompt: "Typed.", File: "~/repo/agents/reviewer.md"}
	ok(t)(SaveSubagent("", s))
	if _, err := os.Stat(filepath.Join(Dir(), "subagents/reviewer.md")); !os.IsNotExist(err) {
		t.Errorf("the library's own file too: %v", err)
	}
	if v := subagentViewOf(t, "reviewer"); v.Path != mine || v.File != mine || v.Prompt != "The repo's prompt." || v.Description != "From the repo." {
		t.Errorf("definition from the user's file: %+v", v)
	}
	// a git pull, as keepSubagentFiles sees it while magpie runs
	write(t, mine, "---\nname: reviewer\ndescription: From the repo.\n---\n\nPulled.\n")
	keepSubagentFiles()
	if v := subagentViewOf(t, "reviewer"); v.Prompt != "Pulled." {
		t.Errorf("definition after a pull: %q", v.Prompt)
	}
	// one not there yet is written
	other := filepath.Join(h, "repo/agents/new.md")
	ok(t)(SaveSubagent("", Subagent{Name: "new", Description: "New.", Prompt: "New.", Agents: []string{}, File: other}))
	if !strings.Contains(read(t, other), "New.") {
		t.Errorf("new.md: %q", read(t, other))
	}
	ok(t)(RemoveSubagents([]string{"reviewer", "new"}))
	if !strings.Contains(read(t, mine), "Pulled.") || read(t, other) == "" {
		t.Error("removing took the user's own files")
	}

	for _, bad := range []string{"repo/x.md", filepath.Join(h, "repo/x.txt"), filepath.Join(Dir(), "x.md"), filepath.Join(h, "repo")} {
		if _, err := SaveSubagent("", Subagent{Name: "bad", Description: "x", Prompt: "x", File: bad}); err == nil {
			t.Errorf("kept in %s", bad)
		}
	}
	ok(t)(SaveCommand("", Command{Name: "given", Description: "Given", Prompt: "Run the command.", Agents: []string{"pi"}}))
	prompt := filepath.Join(h, ".pi/agent/prompts/given.md")
	if _, err := SaveSubagent("", Subagent{Name: "bad", Description: "x", Prompt: "x", File: prompt}); err == nil || !strings.Contains(err.Error(), "magpie writes") {
		t.Errorf("a file owned by a Library prompt was accepted: %v", err)
	}
	write(t, filepath.Join(h, "repo/broken.md"), "no front matter")
	if _, err := SaveSubagent("", Subagent{Name: "broken", Description: "x", Prompt: "x", File: filepath.Join(h, "repo/broken.md")}); err == nil {
		t.Error("kept in a file that isn't a subagent")
	}
}

// The file is this computer's: a bundle carries none, and Put keeps the
// file each subagent here is kept in.
func TestSubagentFileNotCarried(t *testing.T) {
	h := sandbox(t)
	mine := filepath.Join(h, "repo/reviewer.md")
	ok(t)(SaveSubagent("", Subagent{Name: "reviewer", Description: "Reviews.", Prompt: "Review.", Agents: []string{}, File: mine}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if c := (*b.Subagents)[0]; c.File != "" || c.FileHash != "" {
		t.Fatalf("carried: %q %q", c.File, c.FileHash)
	}
	(*b.Subagents)[0].Prompt = "From the other computer."
	if _, err := Put(b); err != nil {
		t.Fatal(err)
	}
	l, _ := load()
	if s := l.subagent("reviewer"); s.File != mine || !strings.Contains(read(t, mine), "From the other computer.") {
		t.Errorf("after put: %+v, file %q", s, read(t, mine))
	}
}
