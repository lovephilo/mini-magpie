package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// piPrompts puts Pi's own prompt files (testdata/pi-prompts, from Pi's
// repository .pi/prompts) in the sandbox's ~/.pi/agent/prompts, and says
// each one's bytes by path.
func piPrompts(t *testing.T, h string) map[string]string {
	t.Helper()
	ents, err := os.ReadDir("testdata/pi-prompts")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join("testdata/pi-prompts", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(h, ".pi/agent/prompts", e.Name())
		write(t, f, string(b))
		m[f] = string(b)
	}
	return m
}

func probeCommands(t *testing.T) *CommandProbe {
	t.Helper()
	p, err := ProbeCommands()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func candidate(p *CommandProbe, name string) []CommandCandidate {
	var r []CommandCandidate
	for _, c := range p.Candidates {
		if c.Name == name {
			r = append(r, c)
		}
	}
	return r
}

func candidatePaths(p *CommandProbe) []string {
	var r []string
	for _, c := range p.Candidates {
		r = append(r, c.Path)
	}
	return r
}

// The prompts the user made in Pi are taken into the library as they
// are: Pi keeps its files byte for byte, magpie takes them as its own,
// nothing is doubled, and Pi's $@ reads as $ARGUMENTS.
func TestCommandImportPiPrompts(t *testing.T) {
	h := sandbox(t)
	file := filepath.Join(h, ".pi/agent/prompts/pr.md")
	pi := piPrompts(t, h)
	p := probeCommands(t)
	if len(p.Candidates) != len(pi) || len(p.Left) != 0 {
		t.Fatalf("found: %+v", p)
	}
	pr := candidate(p, "pr")
	if len(pr) != 1 {
		t.Fatalf("pr: %+v", pr)
	}
	if pr[0].Description != "Review PRs from URLs with structured issue and code analysis" ||
		!strings.HasPrefix(pr[0].Prompt, "You are given one or more GitHub PR URLs: $ARGUMENTS\n") ||
		strings.Contains(pr[0].Prompt, "$@") || pr[0].State != "" || pr[0].Clash ||
		!slices.Equal(pr[0].Agents, []string{"pi"}) || pr[0].Files["pi"] != file {
		t.Fatalf("pr: %+v", pr[0])
	}
	res := ok(t)(ImportCommands(candidatePaths(p)))
	if res.Commands == nil || len(res.Commands.Added) != len(pi) || len(res.Commands.Joined) != 0 {
		t.Fatalf("imported: %+v", res.Commands)
	}
	for f, b := range pi {
		if got := read(t, f); got != b {
			t.Errorf("%s was rewritten:\n%s", f, got)
		}
	}
	ents, _ := os.ReadDir(filepath.Join(h, ".pi/agent/prompts"))
	if len(ents) != len(pi) {
		t.Errorf("Pi's prompts after the import: %d files, want %d", len(ents), len(pi))
	}
	l, _ := load()
	c := l.command("pr")
	if c == nil || !slices.Equal(c.Agents, []string{"pi"}) || !strings.Contains(c.Prompt, "$ARGUMENTS") {
		t.Fatalf("library's pr: %+v", c)
	}
	if !slices.ContainsFunc(l.Applied["pi"].Commands, func(f SubagentFile) bool { return f.Name == "pr" && f.Path == file }) {
		t.Errorf("Pi's pr isn't magpie's: %+v", l.Applied["pi"].Commands)
	}
	// found again: they are magpie's now
	if p := probeCommands(t); len(p.Candidates) != 0 {
		t.Errorf("found again: %+v", p.Candidates)
	}

	// edited here: Pi's file says the new prompt, in Pi's place
	c.Prompt = "Review $ARGUMENTS."
	ok(t)(SaveCommand("pr", *c))
	if got := read(t, file); got != "---\ndescription: \"Review PRs from URLs with structured issue and code analysis\"\n---\n\nReview $ARGUMENTS.\n" {
		t.Errorf("Pi's pr after an edit:\n%s", got)
	}
	if v, _ := load(); v.command("pr").Taken["pi"] == nil {
		t.Error("an edit lost where pr came from")
	}

	// renamed: the new name's file is written in Pi's folder, the old goes
	c.Name = "review"
	ok(t)(SaveCommand("pr", *c))
	if v, _ := load(); v.command("review").Taken != nil {
		t.Errorf("a rename kept the old file: %+v", v.command("review").Taken)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("pr.md stayed after the rename: %v", err)
	}
	if got := read(t, filepath.Join(h, ".pi/agent/prompts/review.md")); !strings.Contains(got, "Review $ARGUMENTS.") {
		t.Errorf("review.md: %q", got)
	}
}

// Where a command came from is this computer's: never carried, and a
// bundle put here keeps it.
func TestCommandImportNotCarried(t *testing.T) {
	h := sandbox(t)
	file := filepath.Join(h, ".pi/agent/prompts/pr.md")
	pi := piPrompts(t, h)
	ok(t)(ImportCommands([]string{file}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range *b.Commands {
		if c.Taken != nil {
			t.Fatalf("carried: %+v", c.Taken)
		}
	}
	ok(t)(Put(b))
	l, _ := load()
	if c := l.command("pr"); c == nil || c.Taken["pi"] == nil {
		t.Fatalf("put lost where pr came from: %+v", c)
	}
	if read(t, file) != pi[file] {
		t.Errorf("Pi's pr after put:\n%s", read(t, file))
	}
}
