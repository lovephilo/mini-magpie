package backup

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// A backup file carries the library's subagents, and restoring it on
// another computer puts them in its library; an older file, made before
// subagents were carried, leaves the ones there.
func TestBackupFileCarriesSubagents(t *testing.T) {
	home(t)
	subagents := []*library.Subagent{{Name: "reviewer", Description: "Reviews a diff",
		Prompt: "Report bugs only.", MCP: []string{"gh"}, Agents: []string{"claude"}}}
	if _, err := library.Put(&library.Bundle{Subagents: &subagents}); err != nil {
		t.Fatal(err)
	}
	b, err := Collect(false, "test")
	if err != nil || b.Library == nil {
		t.Fatalf("collect library: %v", err)
	}
	data, err := Seal(b, "pw")
	if err != nil {
		t.Fatal(err)
	}
	old := b
	lib := *b.Library
	lib.Subagents = nil // as a magpie before them sealed it
	old.Library = &lib
	older, err := Seal(old, "pw")
	if err != nil {
		t.Fatal(err)
	}

	home(t)
	if _, err := library.SaveSubagent("", library.Subagent{Name: "mine", Description: "Mine", Prompt: "Mine.", Agents: []string{}}); err != nil {
		t.Fatal(err)
	}
	got, err := Open(older, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Restore(got, All); err != nil || !r.Library {
		t.Fatalf("restore older backup: %+v %v", r, err)
	}
	v, err := library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Subagents) != 1 || v.Subagents[0].Name != "mine" || v.Subagents[0].Prompt != "Mine." {
		t.Fatalf("an older backup changed the subagents: %+v", v.Subagents)
	}
	got, err = Open(data, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Restore(got, All); err != nil || !r.Library {
		t.Fatalf("restore: %+v %v", r, err)
	}
	v, err = library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := v.Subagents; len(s) != 1 || s[0].Name != "reviewer" || s[0].Description != "Reviews a diff" || s[0].Prompt != "Report bugs only." ||
		!slices.Equal(s[0].MCP, []string{"gh"}) || !slices.Equal(s[0].Agents, []string{"claude"}) {
		t.Fatalf("subagents restored: %+v", s)
	}
}
