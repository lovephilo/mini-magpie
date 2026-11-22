package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func instrProject(t *testing.T) (h, dir string) {
	t.Helper()
	h = sandbox(t)
	dir = filepath.Join(t.TempDir(), "app")
	gitInit(t, dir)
	ok(t)(AddProject(dir))
	return
}

func setInstr(t *testing.T, dir, text string, agents ...string) *Result {
	t.Helper()
	c := ProjectInstr{Text: &text}
	if agents != nil {
		c.Agents = &agents
	}
	return ok(t)(ProjectInstructions(dir, c))
}

func block(text string) string { return blockBegin + "\n" + text + "\n" + blockEnd }

// A project's instructions (VictorHong1022 on X) go into Pi's project
// file. Turning them off restores the user's text and leaves the user-wide
// file and the project's Git rules as they were.
func TestProjectInstructionsPreserveTheUsersFile(t *testing.T) {
	h, dir := instrProject(t)
	file := filepath.Join(dir, "AGENTS.md")
	global := filepath.Join(h, ".pi", "agent", "AGENTS.md")
	mine := "# Mine\n\nRun make test.\n"
	write(t, file, mine)
	write(t, global, "User-wide instructions.\n")
	setInstr(t, dir, "Use pnpm here.", "pi")
	if got, want := read(t, file), mine+"\n"+block("Use pnpm here.")+"\n"; got != want {
		t.Errorf("AGENTS.md = %q, want %q", got, want)
	}
	if ex := read(t, filepath.Join(dir, ".git", "info", "exclude")); strings.Contains(ex, "/AGENTS.md") {
		t.Errorf("the user's AGENTS.md is in info/exclude:\n%s", ex)
	}
	view := View0(t)
	if len(view.Projects) != 1 {
		t.Fatalf("projects: %+v", view.Projects)
	}
	if p := view.Projects[0]; p.Instr != "Use pnpm here." || !slices.Equal(p.InstrAgents, []string{"pi"}) || !slices.Equal(p.InstrFiles, []string{"AGENTS.md"}) {
		t.Errorf("project: %+v", p)
	}

	setInstr(t, dir, "Use bun here.")
	if got, want := read(t, file), mine+"\n"+block("Use bun here.")+"\n"; got != want {
		t.Errorf("AGENTS.md after edit = %q, want %q", got, want)
	}
	ok(t)(ProjectInstructions(dir, ProjectInstr{Agents: &[]string{}}))
	if got := read(t, file); got != mine {
		t.Errorf("AGENTS.md after off = %q, want %q", got, mine)
	}
	if got := read(t, global); got != "User-wide instructions.\n" {
		t.Errorf("Pi's user-wide AGENTS.md = %q", got)
	}
}

// magpie's part edited in the file is the user's until the project's text
// changes; a part, or a file, the user took out is written again; text
// the user added to a file magpie made keeps the file when turned off.
func TestProjectInstructionsLeaveTheUsersEdits(t *testing.T) {
	_, dir := instrProject(t)
	setInstr(t, dir, "One.", "pi")
	f := filepath.Join(dir, "AGENTS.md")
	edited := "# Theirs\n\n" + block("One, edited.") + "\n"
	write(t, f, edited)
	ok(t)(Sync())
	if got := read(t, f); got != edited {
		t.Errorf("an edited part was written over: %q", got)
	}
	setInstr(t, dir, "Two.")
	if got, want := read(t, f), "# Theirs\n\n"+block("Two.")+"\n"; got != want {
		t.Errorf("AGENTS.md = %q, want %q", got, want)
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	ok(t)(Sync())
	if got, want := read(t, f), block("Two.")+"\n"; got != want {
		t.Errorf("a deleted file came back as %q, want %q", got, want)
	}
	write(t, f, "Mine too.\n\n"+block("Two.")+"\n")
	ok(t)(ProjectInstructions(dir, ProjectInstr{Agents: &[]string{}}))
	if got := read(t, f); got != "Mine too.\n" {
		t.Errorf("AGENTS.md after off = %q", got)
	}
}

// Pi accepts existing CLAUDE.md files and gives AGENTS.override.md precedence
// over AGENTS.md. The managed block follows the file Pi reads.
func TestProjectInstructionsTheFileTheAgentReads(t *testing.T) {
	_, dir := instrProject(t)
	legacy := filepath.Join(dir, "CLAUDE.md")
	write(t, legacy, "Legacy.\n")
	setInstr(t, dir, "Here.", "pi")
	if got := read(t, legacy); got != "Legacy.\n\n"+block("Here.")+"\n" {
		t.Errorf("CLAUDE.md = %q", got)
	}
	gone(t, filepath.Join(dir, "AGENTS.md"))

	write(t, filepath.Join(dir, "AGENTS.md"), "Base.\n")
	write(t, filepath.Join(dir, "AGENTS.override.md"), "Override.\n")
	ok(t)(Sync())
	if got := read(t, filepath.Join(dir, "AGENTS.override.md")); got != "Override.\n\n"+block("Here.")+"\n" {
		t.Errorf("AGENTS.override.md = %q", got)
	}
	if got := read(t, filepath.Join(dir, "AGENTS.md")); got != "Base.\n" {
		t.Errorf("AGENTS.md = %q", got)
	}
	if got := read(t, legacy); got != "Legacy.\n" {
		t.Errorf("CLAUDE.md after adding override = %q", got)
	}
}

// A file of the user's written with CRLF keeps its line ends.
func TestProjectInstructionsKeepCRLF(t *testing.T) {
	_, dir := instrProject(t)
	f := filepath.Join(dir, "AGENTS.md")
	write(t, f, "Mine.\r\nMore.\r\n")
	setInstr(t, dir, "Here.", "pi")
	if got, want := read(t, f), "Mine.\r\nMore.\r\n\r\n"+strings.ReplaceAll(block("Here."), "\n", "\r\n")+"\r\n"; got != want {
		t.Errorf("AGENTS.md = %q, want %q", got, want)
	}
	ok(t)(ProjectInstructions(dir, ProjectInstr{Agents: &[]string{}}))
	if got := read(t, f); got != "Mine.\r\nMore.\r\n" {
		t.Errorf("AGENTS.md after off = %q", got)
	}
}

// A project file that is, links followed, an agent's user-wide
// instructions file is left alone and said so: the shared part and the
// project's would fight over the same lines.
func TestProjectInstructionsNeverAnAgentsOwnFile(t *testing.T) {
	_, dir := instrProject(t)
	piDir := filepath.Join(dir, "pi-agent")
	t.Setenv("PI_CODING_AGENT_DIR", piDir)
	global := filepath.Join(piDir, "AGENTS.md")
	write(t, global, "Global.\n")
	// A target inside the project isolates the user-wide file check.
	symlinkAt(t, global, filepath.Join(dir, "AGENTS.md"))
	text := "Here."
	res, err := ProjectInstructions(dir, ProjectInstr{Text: &text, Agents: &[]string{"pi"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) != 1 || res.Problems[0].What != "project:instructions" || !strings.Contains(res.Problems[0].Error, "user-wide instructions file") {
		t.Errorf("problems: %+v", res.Problems)
	}
	if got := read(t, global); got != "Global.\n" {
		t.Errorf("the user-wide AGENTS.md = %q", got)
	}
}

// A project removed takes its instructions out of its files.
func TestRemoveProjectTakesItsInstructionsOut(t *testing.T) {
	for _, tt := range []struct {
		name string
		text string
	}{
		{name: "existing file", text: "Mine.\n"},
		{name: "generated file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, dir := instrProject(t)
			file := filepath.Join(dir, "AGENTS.md")
			if tt.text != "" {
				write(t, file, tt.text)
			}
			setInstr(t, dir, "Here.", "pi")
			if got := read(t, file); !strings.Contains(got, block("Here.")) {
				t.Fatalf("AGENTS.md before removal = %q", got)
			}
			exclude := filepath.Join(dir, ".git", "info", "exclude")
			if tt.text == "" && !strings.Contains(read(t, exclude), "/AGENTS.md\n") {
				t.Error("the generated AGENTS.md is missing from info/exclude")
			}

			ok(t)(RemoveProject(dir, false))
			if tt.text == "" {
				gone(t, file)
			} else if got := read(t, file); got != tt.text {
				t.Errorf("AGENTS.md after removal = %q", got)
			}
			if strings.Contains(read(t, exclude), "/AGENTS.md\n") {
				t.Error("info/exclude still lists AGENTS.md")
			}
			if projects := View0(t).Projects; len(projects) != 0 {
				t.Errorf("projects after removal: %+v", projects)
			}
		})
	}
}

// An agent magpie knows no project file of is refused.
func TestProjectInstructionsUnknownAgent(t *testing.T) {
	_, dir := instrProject(t)
	if _, err := ProjectInstructions(dir, ProjectInstr{Agents: &[]string{"dsh"}}); err == nil {
		t.Error("dsh was taken")
	}
}

// A project's instructions follow its Git worktrees and can be withdrawn
// from the worktree's own instructions file.
func TestProjectInstructionsFollowWorktrees(t *testing.T) {
	_, dir := instrProject(t)
	setInstr(t, dir, "Here.", "pi")

	// git worktree add ../app-wt
	wt := filepath.Join(filepath.Dir(dir), "app-wt")
	own := filepath.Join(dir, ".git", "worktrees", "app-wt")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+own+"\n")
	write(t, filepath.Join(own, "gitdir"), filepath.Join(wt, ".git")+"\n")
	write(t, filepath.Join(own, "commondir"), "../..\n")
	f := filepath.Join(wt, "AGENTS.md")
	write(t, f, "The branch's own.\n")
	keepProjectTrees()
	if got := read(t, f); got != "The branch's own.\n\n"+block("Here.")+"\n" {
		t.Fatalf("the worktree's AGENTS.md = %q", got)
	}

	ok(t)(ProjectInstructions(dir, ProjectInstr{Agents: &[]string{}}))
	if got := read(t, f); got != "The branch's own.\n" {
		t.Errorf("the worktree's AGENTS.md after off = %q", got)
	}
}
