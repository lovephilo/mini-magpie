package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/library"
)

// magpie library mcp off|on <name> (swang20201 on X): off takes the
// server from its agents and keeps it; on gives it back to them; a flag
// is never taken as a name.
func TestLibraryMCPOffOn(t *testing.T) {
	h := t.TempDir()
	for k, v := range map[string]string{"HOME": h, "USERPROFILE": h, "XDG_CONFIG_HOME": filepath.Join(h, ".config"), "APPDATA": "", "LOCALAPPDATA": ""} {
		t.Setenv(k, v)
	}
	writePiLibraryFixture(t)
	if _, err := library.SaveServer("", library.Server{Name: "fs", Transport: "stdio", Command: "npx", Env: map[string]string{"K": "v"}, Agents: []string{"pi"}}); err != nil {
		t.Fatal(err)
	}
	server := func() library.ServerView {
		t.Helper()
		v, err := library.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range v.Servers {
			if s.Name == "fs" {
				return s
			}
		}
		t.Fatal("fs is gone")
		return library.ServerView{}
	}

	if err := libraryCmd([]string{"library", "mcp", "off", "fs"}); err != nil {
		t.Fatal(err)
	}
	if s := server(); !s.Hidden || len(s.Agents) != 0 || !slices.Equal(s.Paused, []string{"pi"}) || s.Env["K"] != "v" {
		t.Fatalf("off: %+v", s.Server)
	}
	if err := libraryCmd([]string{"library", "mcp", "on", "--help"}); err == nil {
		t.Error("a flag was taken as a server's name")
	}
	if err := libraryCmd([]string{"library", "mcp", "on", "fs"}); err != nil {
		t.Fatal(err)
	}
	if s := server(); s.Hidden || !slices.Equal(s.Agents, []string{"pi"}) || s.Env["K"] != "v" {
		t.Fatalf("on: %+v", s.Server)
	}
}
