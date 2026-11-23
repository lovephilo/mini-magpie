package library

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// A file where an agent keeps its folder (~/.Pi, another tool's) is not
// that agent, even with a Pi of another tool's on PATH: the library
// neither lists it nor writes it, and says nothing went wrong with it.
// Before, every change said "open ~/.Pi/AGENTS.md: not a directory".
func TestAgentHomeTakenByAFile(t *testing.T) {
	h := sandbox(t, "claude", "gemini")
	os.RemoveAll(filepath.Join(h, ".pi/agent"))
	write(t, filepath.Join(h, ".pi/agent"), "ls -la\n")
	if runtime.GOOS != "windows" {
		bin := filepath.Join(h, "bin")
		testenv.Program(t, filepath.Join(bin, "pi"), "#!/bin/sh\n")
		t.Setenv("PATH", bin)
	}
	a, err := agent.Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	if a.Detected() {
		t.Error("DeepSeek Harness detected with ~/.Pi a file")
	}
	if slices.Contains(ids(Targets()), "pi") {
		t.Errorf("Pi is a target: %v", ids(Targets()))
	}

	// a part of an agent that is there, where a file is in the way: that
	// part is left out, the rest given
	write(t, filepath.Join(h, ".gemini/skills"), "")
	g := targetByID("gemini")
	if g == nil || g.Skills != "" || g.Instructions == "" || g.MCP == nil {
		t.Errorf("gemini target: %+v", g)
	}

	shared := "Use tabs."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"claude", "gemini", "pi"}}))
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"claude", "gemini"}}))
	ok(t)(Sync())
	if b, err := os.ReadFile(filepath.Join(h, ".pi/agent")); err != nil || string(b) != "ls -la\n" {
		t.Errorf("~/.Pi: %q %v", b, err)
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, av := range v.Agents {
		if av.ID == "pi" {
			t.Errorf("the page lists Pi: %+v", av)
		}
	}
}
