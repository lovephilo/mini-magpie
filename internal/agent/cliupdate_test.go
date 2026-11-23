package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func TestNewerVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"2.1.3", "2.1.2", true},
		{"2.1.2", "2.1.3", false},
		{"2.1.3", "2.1.3", false},
		{"0.10.0", "0.9.9", true},
		{"1.0", "1.0.0", false},
		{"1.0.1", "1.0", true},
		{"v1.2.0", "1.1.9", true},
		{"1.0.89", "1.0.87-0", true},
		{"1.0.87", "1.0.87-0", true},
		{"1.0.87-0", "1.0.87", false},
		{"1.0.87-beta.10", "1.0.87-beta.9", true},
		{"1.0.87-beta.2", "1.0.87-alpha.9", true},
		{"0.74.0", "0.3.0", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// InstalledVersion asks the CLI on PATH itself (the library tells Pi 0.99's
// own MCP by it), again once the binary changes, and "" when there is none.
func TestInstalledVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script for pi")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	a := &Agent{ID: "pi", Bin: "pi"}
	if v := a.InstalledVersion(); v != "" {
		t.Errorf("none on PATH: %q", v)
	}
	p := filepath.Join(bin, "pi")
	for _, c := range []struct{ out, want string }{{"0.98.2", "0.98.2"}, {"pi 0.99.0\n", "0.99.0"}} {
		testenv.Program(t, p, "#!/bin/sh\necho '"+c.out+"'\n")
		if v := a.InstalledVersion(); v != c.want {
			t.Errorf("%q: %q", c.out, v)
		}
	}
	if v := (&Agent{ID: "unknown-cli", Bin: "pi"}).InstalledVersion(); v != "" {
		t.Errorf("a CLI magpie doesn't know: %q", v)
	}
}

func TestParseCLIVersion(t *testing.T) {
	for out, want := range map[string]string{
		"2.1.284 (Claude Code)\n": "2.1.284",
		"codex-cli 0.155.1":       "0.155.1",
		"0.61.0":                  "0.61.0",
		"GitHub Copilot CLI 1.0.87-0.\nRun 'copilot update' to check for updates.": "1.0.87-0",
		"crush version v0.3.0":  "0.3.0",
		"omp/16.3.5":            "16.3.5",
		"\x1b[1m1.18.32\x1b[0m": "1.18.32",
		"command not found":     "",
		"":                      "",
	} {
		if got := parseVersion(out); got != want {
			t.Errorf("parseVersion(%q) = %q, want %q", out, got, want)
		}
	}
}

// file makes a file (and its folders) in a temp tree, executable.
func file(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(body, "#!") {
		testenv.Program(t, path, body)
	} else if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// link makes a symlink at path to target, as npm, bun, Homebrew and the
// vendors' installers do.
func link(t *testing.T, target, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	return path
}

// Pi's update follows the package manager that installed it, including the
// older npm package name that existing installations may still use.
func TestPiInstallSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package manager links on macOS and Linux")
	}
	tempDir := func(t *testing.T) string {
		t.Helper()
		path, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, pkg := range []string{"@earendil-works/pi-coding-agent", "@mariozechner/pi-coding-agent"} {
		t.Run(pkg, func(t *testing.T) {
			prefix := tempDir(t)
			file(t, filepath.Join(prefix, "lib/node_modules", pkg, "dist/cli.js"), "")
			npm := file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\n")
			bin := link(t, "../lib/node_modules/"+pkg+"/dist/cli.js", filepath.Join(prefix, "bin/pi"))
			if u := howInstalled(cliSpecs["pi"], bin); u == nil || u.via != "npm" || !reflect.DeepEqual(u.cmd, []string{npm, "install", "-g", "--prefix", prefix, pkg + "@latest"}) {
				t.Fatalf("npm updater: %+v", u)
			}
		})
	}
	t.Run("bun", func(t *testing.T) {
		home := t.TempDir()
		pkg := "@earendil-works/pi-coding-agent"
		file(t, filepath.Join(home, ".bun/install/global/node_modules", pkg, "dist/cli.js"), "")
		bun := file(t, filepath.Join(home, ".bun/bin/bun"), "#!/bin/sh\n")
		bin := link(t, "../install/global/node_modules/"+pkg+"/dist/cli.js", filepath.Join(home, ".bun/bin/pi"))
		if u := howInstalled(cliSpecs["pi"], bin); u == nil || u.via != "bun" || !reflect.DeepEqual(u.cmd, []string{bun, "add", "-g", pkg + "@latest"}) {
			t.Fatalf("bun updater: %+v", u)
		}
	})
	t.Run("pnpm", func(t *testing.T) {
		home := t.TempDir()
		pkg := "@earendil-works/pi-coding-agent"
		pnpm := file(t, filepath.Join(home, "bin/pnpm"), "#!/bin/sh\n")
		t.Setenv("PATH", filepath.Dir(pnpm))
		bin := file(t, filepath.Join(home, "pnpm/pi"), "#!/bin/sh\nexec node node_modules/"+pkg+"/dist/cli.js\n")
		if u := howInstalled(cliSpecs["pi"], bin); u == nil || u.via != "pnpm" || !reflect.DeepEqual(u.cmd, []string{pnpm, "add", "-g", pkg + "@latest"}) {
			t.Fatalf("pnpm updater: %+v", u)
		}
	})
	t.Run("brew", func(t *testing.T) {
		prefix := tempDir(t)
		file(t, filepath.Join(prefix, "Cellar/pi-coding-agent/1.0/bin/pi"), "")
		brew := file(t, filepath.Join(prefix, "bin/brew"), "#!/bin/sh\n")
		bin := link(t, "../Cellar/pi-coding-agent/1.0/bin/pi", filepath.Join(prefix, "bin/pi"))
		if u := howInstalled(cliSpecs["pi"], bin); u == nil || u.via != "brew" || !reflect.DeepEqual(u.cmd, []string{brew, "upgrade", "pi-coding-agent"}) {
			t.Fatalf("brew updater: %+v", u)
		}
	})
}

// The whole of it with a fake CLI, a fake registry and a fake update:
// nothing real is installed or updated.
func TestUpdateCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as the CLI")
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	prefix := filepath.Join(tmp, "node")
	verFile := filepath.Join(tmp, "version")
	os.WriteFile(verFile, []byte("0.60.0\n"), 0o644)
	file(t, filepath.Join(prefix, "lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js"), "#!/bin/sh\n/bin/cat "+verFile+"\n")
	file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\nexit 1\n")
	link(t, "../lib/node_modules/@earendil-works/pi-coding-agent/dist/cli.js", filepath.Join(prefix, "bin/pi"))
	t.Setenv("PATH", filepath.Join(prefix, "bin"))

	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/@earendil-works/pi-coding-agent/latest" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"name":"@earendil-works/pi-coding-agent","version":"0.61.0"}`))
	}))
	defer reg.Close()
	oldReg, oldRun := npmRegistry, runUpdate
	npmRegistry = reg.URL + "/"
	versions, latests = memo{}, memo{}
	var ran [][]string
	bump := "0.61.0"
	runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
		ran = append(ran, u.cmd)
		os.WriteFile(verFile, []byte(bump+"\n"), 0o644)
		return []byte("added 1 package"), nil
	}
	t.Cleanup(func() { npmRegistry, runUpdate = oldReg, oldRun; versions, latests = memo{}, memo{} })

	a := &Agent{ID: "pi", Name: "Pi", Bin: "pi"}
	c, ok := a.CLI()
	if !ok || c.Version != "0.60.0" || c.Latest != "0.61.0" || !c.Update || c.Via != "npm" {
		t.Fatalf("before: %+v", c)
	}
	c, err := a.UpdateCLI()
	if err != nil || c.Version != "0.61.0" || c.Update {
		t.Fatalf("after: %+v, %v", c, err)
	}
	if len(ran) != 1 || !strings.HasSuffix(strings.Join(ran[0], " "), "install -g --prefix "+prefix+" @earendil-works/pi-coding-agent@latest") {
		t.Errorf("ran %q", ran)
	}

	// an update that leaves it as it was says so
	os.WriteFile(verFile, []byte("0.59.0\n"), 0o644)
	versions.forget(filepath.Join(prefix, "bin/pi"))
	bump = "0.59.0"
	if _, err := a.UpdateCLI(); err == nil || !strings.Contains(err.Error(), "still 0.59.0") {
		t.Errorf("no change: %v", err)
	}

	// An unknown agent has no built-in updater.
	if _, ok := (&Agent{ID: "unknown"}).CLI(); ok {
		t.Error("unknown agent has a CLI")
	}
}

// An agent's CLI installed with bun is updated by bun add -g, which can't
// use a SOCKS5 proxy (#1409): it is given the bridge in front of it. npm,
// which can, is given the proxy as it is.
func TestUpdateWithBunBridgesSOCKS(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const socks = "socks5://127.0.0.1:4401"
	names := []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
	for _, k := range names {
		t.Setenv(k, socks)
	}
	// the proxy URLs only: NO_PROXY's hosts or Node's NODE_USE_ENV_PROXY=1,
	// set on the machine running the test, name no proxy
	proxies := func(env []string) []string {
		var out []string
		for _, kv := range env {
			if k, v, _ := strings.Cut(kv, "="); slices.Contains(names, k) && v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	bun := proxies(updateEnv(&updater{via: "bun", cmd: []string{"bun", "add", "-g", "x@latest"}}))
	if len(bun) == 0 {
		t.Fatal("bun is given no proxy")
	}
	for _, v := range bun {
		if !strings.HasPrefix(v, "http://127.0.0.1:") {
			t.Fatalf("bun is given %s", v)
		}
	}
	for _, v := range proxies(updateEnv(&updater{via: "npm", cmd: []string{"npm", "i", "-g", "x@latest"}})) {
		if v != socks {
			t.Fatalf("npm is given %s", v)
		}
	}
}
