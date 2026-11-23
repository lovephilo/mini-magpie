package davsync

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/backup"
	"github.com/lovephilo/mini-magpie/internal/library"
)

// A saved hook and its historical assignment sync to the second computer's
// Library. Deleting it there syncs the removal back to the first computer.
func TestSyncHooks(t *testing.T) {
	fake := &fakeDAV{files: map[string][]byte{}, etags: map[string]string{}, dirs: map[string]bool{"/dav": true}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx := context.Background()
	cfg := Config{URL: srv.URL + "/dav/", User: "me", Password: "pw", Passphrase: "correct horse", Keys: true, Agents: true}
	now := func(t *testing.T) {
		t.Helper()
		if err := Now(ctx); err != nil {
			t.Fatal(err)
		}
		if v := Status(); v.Error != "" {
			t.Fatalf("sync: %+v", v)
		}
	}
	a, b := newComputer(t), newComputer(t)
	a.use(t)
	want := library.Hook{Name: "done", Event: "turn-end", Command: "echo done", Agents: []string{"claude"}}
	hooks := []*library.Hook{&want}
	if _, err := library.Put(&library.Bundle{Hooks: &hooks}); err != nil {
		t.Fatal(err)
	}
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)

	b.use(t)
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)
	v, err := library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if h := v.Hooks; len(h) != 1 || h[0].Name != want.Name || h[0].Event != want.Event || h[0].Command != want.Command || !slices.Equal(h[0].Agents, want.Agents) {
		t.Fatalf("b's Library hook: %+v", h)
	}
	puts := fake.puts
	now(t)
	if fake.puts != puts {
		t.Fatalf("b pushed back the hooks it brought in (%d puts)", fake.puts-puts)
	}

	if _, err := library.RemoveHooks([]string{want.Name}); err != nil {
		t.Fatal(err)
	}
	now(t)
	a.use(t)
	now(t)
	v, err = library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Hooks) != 0 {
		t.Errorf("the hook is still in a's Library after b removed it: %+v", v.Hooks)
	}
}

// A library with no hooks hashes as it did before they were carried, so a
// magpie that starts carrying them doesn't see a change to sync.
func TestNoHooksHashAsBefore(t *testing.T) {
	none := []*library.Hook{}
	with := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}, Hooks: &none}}
	before := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}}}
	if hashes(with)["library"] != hashes(before)["library"] {
		t.Error("an empty list of hooks changed the library's hash")
	}
	one := []*library.Hook{{Name: "done", Event: "turn-end", Command: "echo done"}}
	with.Library.Hooks = &one
	if hashes(with)["library"] == hashes(before)["library"] {
		t.Error("a hook didn't change the library's hash")
	}
}
