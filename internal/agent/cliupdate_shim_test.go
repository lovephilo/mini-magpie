package agent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func resetShims(t *testing.T) {
	shimTargets, versions = memo{}, memo{}
	t.Cleanup(func() { shimTargets, versions = memo{}, memo{} })
}

// miseNode lays out mise's node@22 as `mise use -g node@22` and
// `npm install -g @earendil-works/pi-coding-agent` left it on a Mac: installs/node/22 a link to
// 22.23.3, whose bin/pi leads into lib/node_modules, beside mise's own npm
// (a script that runs mise reshim after a global install).
func miseNode(t *testing.T, data string) (prefix string) {
	prefix = filepath.Join(data, "installs/node/22.23.3")
	file(t, filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js"), "#!/bin/sh\necho 0.9.2\n")
	file(t, filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent/package.json"), `{"name":"@earendil-works/pi-coding-agent","version":"0.9.2"}`)
	file(t, filepath.Join(prefix, "bin/npm"), "#!/usr/bin/env bash\n# This script wraps npm so to run `mise reshim` after global installs and uninstalls\n")
	link(t, "../lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js", filepath.Join(prefix, "bin/pi"))
	link(t, "./22.23.3", filepath.Join(data, "installs/node/22"))
	return prefix
}

// An agent installed with npm -g under mise's Node is found on PATH as
// mise's shim, ~/.local/share/mise/shims/pi, a link to the mise binary,
// which says nothing of npm (flp on Discord). The program it runs is asked
// of mise (mise which pi, as it answered: …/installs/node/22/bin/pi),
// and updated with that Node's own npm into its own prefix, then mise
// reshim.
func TestMiseShimIsNodesNpm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mise's shims are links to mise here; Windows' are TestMiseShimWindows")
	}
	resetShims(t)
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	data := filepath.Join(home, ".local/share/mise")
	prefix := miseNode(t, data)
	asked := filepath.Join(tmp, "asked")
	// mise's which: run from the home folder, with the shim's command
	mise := file(t, filepath.Join(tmp, "mise-dl/mise"), "#!/bin/sh\necho \"$PWD $*\" >> '"+asked+"'\n"+
		"[ \"$1 $2\" = 'which pi' ] || { echo \"mise ERROR $2 is not a mise bin. Perhaps you need to install it first.\" >&2; exit 1; }\n"+
		"echo '"+filepath.Join(data, "installs/node/22/bin/pi")+"'\n")
	shims := filepath.Join(data, "shims")
	pi := link(t, mise, filepath.Join(shims, "pi"))
	link(t, mise, filepath.Join(shims, "npm"))
	t.Setenv("PATH", shims)

	real, u := installedAt(cliSpecs["pi"], pi)
	if real != filepath.Join(data, "installs/node/22/bin/pi") {
		t.Errorf("program: %q", real)
	}
	if u == nil || u.via != "npm" || u.path != filepath.Join(prefix, "bin") {
		t.Fatalf("mise's shim: %+v", u)
	}
	if want := []string{filepath.Join(prefix, "bin/npm"), "install", "-g", "--prefix", prefix, "@earendil-works/pi-coding-agent@latest"}; !reflect.DeepEqual(u.cmd, want) {
		t.Errorf("update %q, want %q", u.cmd, want)
	}
	if want := []string{mise, "reshim"}; !reflect.DeepEqual(u.reshim, want) {
		t.Errorf("reshim %q, want %q", u.reshim, want)
	}
	if b, _ := os.ReadFile(asked); string(b) != home+" which pi\n" {
		t.Errorf("mise was asked %q", b)
	}
	// asked once, not on every look at the Agents page
	installedAt(cliSpecs["pi"], pi)
	if b, _ := os.ReadFile(asked); strings.Count(string(b), "\n") != 1 {
		t.Errorf("mise asked again: %q", b)
	}
	// its version from its package, not by running the shim
	if v := installedVersion(real); v != "0.9.2" {
		t.Errorf("version %q", v)
	}

	// a command mise has no program for: nothing offered, as before
	other := link(t, mise, filepath.Join(shims, "other"))
	if real, u := installedAt(cliSpec{npm: []string{"other"}}, other); u != nil || real != other {
		t.Errorf("mise which failing: %q %+v", real, u)
	}
	// another agent's package under the same Node is not this one's
	if _, u := installedAt(cliSpec{npm: []string{"other"}}, pi); u != nil {
		t.Errorf("pi's package taken for another CLI: %+v", u)
	}
	// a program that isn't a shim is read as it is: mise not asked
	os.Remove(asked)
	direct := filepath.Join(prefix, "bin/pi")
	if real, u := installedAt(cliSpecs["pi"], direct); real != direct || u == nil || u.reshim != nil {
		t.Errorf("mise activate's PATH: %q %+v", real, u)
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("mise asked about a program that is no shim")
	}
}

// The update itself: mise's npm, then mise reshim, and the version after
// read from the program again.
func TestUpdateCLIThroughMiseShim(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	resetShims(t)
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	data := filepath.Join(home, ".local/share/mise")
	prefix := miseNode(t, data)
	mise := file(t, filepath.Join(tmp, "bin/mise"), "#!/bin/sh\necho '"+filepath.Join(data, "installs/node/22/bin/pi")+"'\n")
	shims := filepath.Join(data, "shims")
	link(t, mise, filepath.Join(shims, "pi"))
	t.Setenv("PATH", shims)

	pkg := filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent/package.json")
	os.WriteFile(pkg, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"0.9.1"}`), 0o644)
	oldReg, oldRun := npmRegistry, runUpdate
	t.Cleanup(func() { npmRegistry, runUpdate = oldReg, oldRun; latests = memo{} })
	latests = memo{}
	latests.get("npm:@earendil-works/pi-coding-agent", "", 1<<40, 1<<40, func() (string, error) { return "0.9.2", nil })
	var ran [][]string
	runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
		ran = append(ran, u.cmd)
		if u.via == "npm" {
			os.WriteFile(pkg, []byte(`{"name":"@earendil-works/pi-coding-agent","version":"0.9.2"}`), 0o644)
		}
		return nil, nil
	}

	a := &Agent{ID: "pi", Name: "Pi", Bin: "pi"}
	c, ok := a.CLI()
	if !ok || c.Version != "0.9.1" || c.Via != "npm" || !c.Update || c.Path != filepath.Join(shims, "pi") {
		t.Fatalf("before: %+v", c)
	}
	c, err := a.UpdateCLI()
	if err != nil || c.Version != "0.9.2" || c.Update {
		t.Fatalf("after: %+v, %v", c, err)
	}
	want := [][]string{{filepath.Join(prefix, "bin/npm"), "install", "-g", "--prefix", prefix, "@earendil-works/pi-coding-agent@latest"}, {mise, "reshim"}}
	if !reflect.DeepEqual(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

// asdf's shim is a script of its own, as asdf 0.20.2's reshim wrote it; the
// program is asked of asdf which. asdf-nodejs's npm reshims by itself.
func TestAsdfShimIsNodesNpm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("asdf has no Windows build")
	}
	resetShims(t)
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	prefix := filepath.Join(home, ".asdf/installs/nodejs/22.0.0")
	file(t, filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js"), "#!/bin/sh\n")
	npm := file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\n")
	link(t, "../lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js", filepath.Join(prefix, "bin/pi"))
	shims := filepath.Join(home, ".asdf/shims")
	pi := filepath.Join(shims, "pi")
	testenv.Program(t, pi, "#!/usr/bin/env bash\n# asdf-plugin: nodejs 22.0.0\nexec asdf exec \"pi\" \"$@\"")
	fake := filepath.Join(tmp, "asdf-dl")
	t.Setenv("PATH", shims+string(os.PathListSeparator)+fake)
	if _, u := installedAt(cliSpecs["pi"], pi); u != nil {
		t.Errorf("no asdf to ask, yet: %+v", u)
	}
	resetShims(t)
	file(t, filepath.Join(fake, "asdf"), "#!/bin/sh\n[ \"$1 $2\" = 'which pi' ] && echo '"+filepath.Join(prefix, "bin/pi")+"'\n")
	real, u := installedAt(cliSpecs["pi"], pi)
	if real != filepath.Join(prefix, "bin/pi") || u == nil || u.reshim != nil {
		t.Fatalf("asdf's shim: %q %+v", real, u)
	}
	if want := []string{npm, "install", "-g", "--prefix", prefix, "@earendil-works/pi-coding-agent@latest"}; !reflect.DeepEqual(u.cmd, want) {
		t.Errorf("update %q, want %q", u.cmd, want)
	}
}
