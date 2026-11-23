package davsync

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/backup"
	"github.com/lovephilo/mini-magpie/internal/library"
)

// A saved subagent and its historical assignments sync to the second
// computer's Library. Deleting it there removes the definition and the
// Library's Markdown file on the first computer.
func TestSyncSubagents(t *testing.T) {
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
	want := library.Subagent{Name: "reviewer", Description: "Reviews a diff",
		Prompt: "Report bugs only.", Agents: []string{"claude", "codex"}}
	subagents := []*library.Subagent{&want}
	if _, err := library.Put(&library.Bundle{Subagents: &subagents}); err != nil {
		t.Fatal(err)
	}
	aFile := filepath.Join(library.Dir(), "subagents", "reviewer.md")
	if _, err := os.Stat(aFile); err != nil {
		t.Fatalf("a's Library subagent file: %v", err)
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
	if s := v.Subagents; len(s) != 1 || s[0].Name != want.Name || s[0].Description != want.Description || s[0].Prompt != want.Prompt || !slices.Equal(s[0].Agents, want.Agents) {
		t.Fatalf("b's Library subagent: %+v", s)
	}
	bFile := filepath.Join(library.Dir(), "subagents", "reviewer.md")
	if got := v.Subagents[0].Path; got != bFile {
		t.Fatalf("b's Library subagent path = %q, want %q", got, bFile)
	}
	if raw, err := os.ReadFile(bFile); err != nil || !strings.Contains(string(raw), want.Prompt) {
		t.Fatalf("b's Library subagent file: %q, %v", raw, err)
	}
	puts := fake.puts
	now(t)
	if fake.puts != puts {
		t.Fatalf("b pushed back the subagents it brought in (%d puts)", fake.puts-puts)
	}

	if _, err := library.RemoveSubagents([]string{want.Name}); err != nil {
		t.Fatal(err)
	}
	now(t)
	a.use(t)
	now(t)
	v, err = library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Subagents) != 0 {
		t.Errorf("the subagent is still in a's Library after b removed it: %+v", v.Subagents)
	}
	if _, err := os.Stat(aFile); !os.IsNotExist(err) {
		t.Errorf("a's Library subagent file was not removed: %v", err)
	}
}

// A library with no subagents hashes as it did before they were carried,
// so a magpie that starts carrying them doesn't see a change to sync.
func TestNoSubagentsHashAsBefore(t *testing.T) {
	none := []*library.Subagent{}
	with := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}, Subagents: &none}}
	before := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}}}
	if hashes(with)["library"] != hashes(before)["library"] {
		t.Error("an empty list of subagents changed the library's hash")
	}
	one := []*library.Subagent{{Name: "reviewer"}}
	with.Library.Subagents = &one
	if hashes(with)["library"] == hashes(before)["library"] {
		t.Error("a subagent didn't change the library's hash")
	}
}
