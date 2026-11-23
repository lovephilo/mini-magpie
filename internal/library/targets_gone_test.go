package library

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// An agent that goes keeps what magpie and the user wrote into its folder:
// a later change writes nothing there and takes nothing away, and its
// instructions file is still its own, never a file a set is kept in. Pi's,
// which goes on every system: on Windows a ~\.codex whose CLI isn't
// found is never taken for a leftover, since other programs there read it
// too (#1482), so this test with codex failed there (#2254, ggbdpq).
func TestGoneAgentKeepsWhatItHas(t *testing.T) {
	h := sandbox(t)
	shared := "Be brief."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &shared, Agents: []string{"pi"}}))
	file := filepath.Join(h, ".pi", "agent", "AGENTS.md")
	write(t, file, "my own notes\n"+read(t, file))
	before := read(t, file)
	if !strings.Contains(before, "Be brief.") {
		t.Fatalf("pi wasn't given the instructions:\n%s", before)
	}
	for _, f := range []string{"pi", "pi.exe"} {
		if err := os.Remove(filepath.Join(h, "bin", f)); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(ids(Targets()), "pi") {
		t.Fatal("pi is a target with its CLI gone")
	}
	other := "Be thorough."
	ok(t)(SaveInstructions(InstructionsChange{Shared: &other}))
	if got := read(t, file); got != before {
		t.Errorf("a change after pi went rewrote its instructions:\n%s\nwas:\n%s", got, before)
	}
	// with no part of magpie's in it, only its being pi's own refuses it
	write(t, file, "my own notes\n")
	if _, err := SaveInstructions(InstructionsChange{Create: &InstrSet{ID: "b", Name: "B", File: file}}); err == nil {
		t.Error("a set was kept in a gone agent's own instructions file")
	}
}

// rtk is a Library page's too (#2254): a gone agent isn't offered it, and
// one left with rtk's hook still shows, for the hook to be taken out.
func TestRTKLeavesGoneAgentsOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake rtk is a shell script")
	}
	h := sandbox(t)
	bin := filepath.Join(h, "bin")
	testenv.Program(t, filepath.Join(bin, "rtk"), fakeRTK)
	for _, f := range []string{"pi", "pi.exe"} {
		if err := os.Remove(filepath.Join(bin, f)); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() bool {
		return slices.ContainsFunc(ReadRTK().Agents, func(a RTKAgent) bool { return a.ID == "pi" })
	}
	if listed() {
		t.Fatal("Pi is offered rtk with its CLI gone")
	}
	if _, err := SetRTK("pi", true); err == nil {
		t.Fatal("rtk was given to Pi with its CLI gone")
	}
	ext := filepath.Join(h, ".pi/agent/extensions/rtk.ts")
	write(t, ext, "export default function() {}")
	if !listed() {
		t.Fatal("Pi, left with rtk's hook, isn't shown to take it out")
	}
	ok := func(v *RTKView, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(SetRTK("pi", false))
	if _, err := os.Stat(ext); !os.IsNotExist(err) {
		t.Fatalf("rtk's extension is still in Pi: %v", err)
	}
}
