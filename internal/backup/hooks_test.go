package backup

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// A backup file carries the library's hooks, and restoring it on another
// computer puts them in its library; an older file, made before hooks were
// carried, leaves the ones there.
func TestBackupFileCarriesHooks(t *testing.T) {
	home(t)
	hooks := []*library.Hook{{Name: "done", Event: "turn-end", Command: "echo done", Agents: []string{"claude"}}}
	if _, err := library.Put(&library.Bundle{Hooks: &hooks}); err != nil {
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
	lib.Hooks = nil // as a magpie before them sealed it
	old.Library = &lib
	older, err := Seal(old, "pw")
	if err != nil {
		t.Fatal(err)
	}

	home(t)
	if _, err := library.SaveHook("", library.Hook{Name: "mine", Event: "prompt", Command: "echo mine", Agents: []string{}}); err != nil {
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
	if len(v.Hooks) != 1 || v.Hooks[0].Name != "mine" || v.Hooks[0].Command != "echo mine" {
		t.Fatalf("an older backup changed the hooks: %+v", v.Hooks)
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
	if h := v.Hooks; len(h) != 1 || h[0].Name != "done" || h[0].Event != "turn-end" || h[0].Command != "echo done" || len(h[0].Agents) != 1 || h[0].Agents[0] != "claude" {
		t.Fatalf("hooks restored: %+v", h)
	}
}
