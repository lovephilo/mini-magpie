package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// Pi can be found on magpie's PATH even when a newly opened terminal does
// not have that folder. Its CLI reports the path and whether it is off PATH.
func TestCLIFoundOffTerminalPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// A Pi npm package under nvm, with its version in package.json.
	node := filepath.Join(home, ".nvm", "versions", "node", "v22.12.0")
	pkg := filepath.Join(node, "lib", "node_modules", "@earendil-works", "pi-coding-agent")
	if err := os.MkdirAll(filepath.Join(pkg, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"@earendil-works/pi-coding-agent","version":"0.162.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "dist", "cli.js"), []byte("#!/bin/sh\necho pi-cli 0.162.1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bindir := filepath.Join(node, "bin")
	if err := os.MkdirAll(bindir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(bindir, exe("pi"))
	if err := os.Symlink(filepath.Join("..", "lib", "node_modules", "@earendil-works", "pi-coding-agent", "dist", "cli.js"), bin); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	// magpie's PATH after UserPath has nvm's folder; the terminal's hasn't
	t.Setenv("PATH", bindir)
	terminal := []string{filepath.Join(home, "elsewhere"), "/usr/bin", "/bin"}
	wasLogin := loginPath
	t.Cleanup(func() { loginPath = wasLogin })
	loginPath = func() []string { return terminal }

	dir := filepath.Join(home, ".pi", "agent")
	pi := &Agent{ID: "pi", Name: "Pi", Bin: "pi", Dir: dir, Path: filepath.Join(dir, "settings.json")}
	if !pi.Detected() {
		t.Fatal("pi on magpie's PATH not detected")
	}
	c, ok := pi.CLI()
	if !ok || c.Version != "0.162.1" {
		t.Fatalf("CLI %+v, %v; want version 0.162.1", c, ok)
	}
	if c.Path != bin || !c.OffPath {
		t.Fatalf("CLI found at %q, off the terminal's PATH %v; want %q, true", c.Path, c.OffPath, bin)
	}

	// the terminal has the folder: nothing more to say
	terminal = append(terminal, bindir)
	if c, _ := pi.CLI(); c.Path != bin || c.OffPath {
		t.Fatalf("on the terminal's PATH: %+v", c)
	}
	// a terminal whose PATH can't be told says nothing either
	terminal = nil
	if c, _ := pi.CLI(); c.OffPath {
		t.Fatalf("terminal's PATH unknown: %+v", c)
	}
}
