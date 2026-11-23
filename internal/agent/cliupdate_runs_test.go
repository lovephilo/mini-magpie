package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// An npm update can report success while the resulting CLI fails to start.
// A retry may repair it; otherwise the error includes a reinstall command.
func TestUpdateCLIChecksItRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts as the CLI")
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	prefix := filepath.Join(tmp, "homebrew")
	pkgDir := filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent")
	pkgJSON := filepath.Join(pkgDir, "package.json")
	exeFile := filepath.Join(pkgDir, "bin/pi.exe")
	// Simulate an update that left the CLI unable to start.
	stub := "#!/bin/sh\necho 'Error: simulated startup failure.' >&2\nexit 1\n"
	works := "#!/bin/sh\necho '2.1.299 (Pi)'\n"
	file(t, pkgJSON, `{"name":"@earendil-works/pi-coding-agent","version":"2.1.298"}`)
	file(t, exeFile, works)
	npm := file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\nexit 1\n")
	link(t, "../lib/node_modules/@earendil-works/pi-coding-agent/bin/pi.exe", filepath.Join(prefix, "bin/pi"))
	t.Setenv("PATH", filepath.Join(prefix, "bin"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))

	oldRun := runUpdate
	t.Cleanup(func() { runUpdate = oldRun; versions, latests = memo{}, memo{} })
	versions, latests = memo{}, memo{}
	latests.get("npm:@earendil-works/pi-coding-agent", "", 1<<40, 1<<40, func() (string, error) { return "2.1.299", nil })
	var ran []string
	mends := true
	runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
		ran = append(ran, strings.Join(u.cmd, " "))
		// npm 11.19.0's log: "reify failed optional dependency …-darwin-arm64", exit 0
		os.WriteFile(pkgJSON, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"2.1.299"}`), 0o644)
		body := stub
		if mends && strings.HasSuffix(u.cmd[len(u.cmd)-1], "--include=optional") {
			body = works
		}
		testenv.WriteProgram(exeFile, body)
		return []byte("changed 1 package in 3s"), nil
	}
	a := &Agent{ID: "pi", Name: "Pi", Bin: "pi"}
	if c, ok := a.CLI(); !ok || c.Via != "npm" || !c.Update || c.Version != "2.1.298" {
		t.Fatalf("before: %+v", c)
	}

	// mended by installing 2.1.299 again with its optional packages
	c, err := a.UpdateCLI()
	if err != nil || c.Version != "2.1.299" {
		t.Fatalf("mended: %+v, %v", c, err)
	}
	want := []string{
		npm + " install -g --prefix " + prefix + " @earendil-works/pi-coding-agent@latest",
		npm + " install -g --prefix " + prefix + " @earendil-works/pi-coding-agent@2.1.299 --include=optional",
	}
	if strings.Join(ran, "\n") != strings.Join(want, "\n") {
		t.Errorf("ran:\n%s\nwant:\n%s", strings.Join(ran, "\n"), strings.Join(want, "\n"))
	}

	// a working update runs nothing more
	ran = nil
	os.WriteFile(pkgJSON, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"2.1.298"}`), 0o644)
	versions = memo{}
	runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
		ran = append(ran, strings.Join(u.cmd, " "))
		os.WriteFile(pkgJSON, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"2.1.299"}`), 0o644)
		return nil, nil
	}
	if _, err := a.UpdateCLI(); err != nil || len(ran) != 1 {
		t.Fatalf("a working update: %v, ran %q", err, ran)
	}

	// not mended: the update fails, saying what pi said and the reinstall
	ran = nil
	mends = false
	os.WriteFile(pkgJSON, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"2.1.298"}`), 0o644)
	versions = memo{}
	runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
		ran = append(ran, strings.Join(u.cmd, " "))
		os.WriteFile(pkgJSON, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"2.1.299"}`), 0o644)
		testenv.WriteProgram(exeFile, stub)
		return nil, nil
	}
	_, err = a.UpdateCLI()
	if err == nil || !strings.Contains(err.Error(), "simulated startup failure") ||
		!strings.Contains(err.Error(), "npm install -g --prefix "+prefix+" @earendil-works/pi-coding-agent@2.1.299 --include=optional") || len(ran) != 2 {
		t.Fatalf("not mended: %v, ran %q", err, ran)
	}
}

// What can't be told isn't taken for broken: a CLI that says its version
// and exits non-zero, one whose interpreter isn't found (127), one that
// prints nothing and exits 0.
func TestRunsBrokenOnlyWhenSure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts as the CLI")
	}
	dir := t.TempDir()
	u := &updater{via: "npm", cmd: []string{"npm"}}
	n := 0
	for body, broken := range map[string]bool{
		"#!/bin/sh\necho 'Error: simulated startup failure.'\nexit 1\n":          true,
		"#!/bin/sh\necho 'tool 1.2.3'\nexit 2\n":                                 false,
		"#!/bin/sh\necho 'env: node: No such file or directory' >&2\nexit 127\n": false,
		"#!/bin/sh\n": false,
	} {
		n++
		bin := file(t, filepath.Join(dir, fmt.Sprint("cli", n)), body)
		if got := runsBroken(context.Background(), bin, u); (got != "") != broken {
			t.Errorf("%q: broken %q, want %v", body, got, broken)
		}
	}
	if got := runsBroken(context.Background(), filepath.Join(dir, "missing"), u); got != "" {
		t.Errorf("a CLI that didn't start: %q", got)
	}
}
