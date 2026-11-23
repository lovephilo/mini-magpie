package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/proc"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Open in terminal on an Agents row (coolmantou on Discord): the page
// sends only the agent's id, and the line Terminal runs is made here from
// the agent's own program. A path that spells shell commands runs that
// program and nothing else, and an id that isn't an agent's opens nothing.
func TestAgentOpenRunsOnlyTheAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the .command file is a POSIX shell's")
	}
	sandboxHome(t)
	// the folder Pi's program is in, named to run commands if
	// its path went into the line unquoted
	dir := filepath.Join(t.TempDir(), `it's a' $(touch made1) `+"`touch made2`"+`; touch made3 #`)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(dir, "pi")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\necho ran >> ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	proc.Forget()
	t.Cleanup(proc.Forget)

	var opened []string
	was := agentTerminal
	agentTerminal = func(run, label, choice string) error { opened = append(opened, run); return nil }
	t.Cleanup(func() { agentTerminal = was })

	h := Handler(nil, nil)
	post := func(id string) int {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"agent": id})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/open", strings.NewReader(string(b))))
		return rec.Code
	}
	// an id that isn't an agent's, whatever it spells, opens nothing
	for _, id := range []string{"pi; touch made4", "pi'$(touch made5)'", "codex"} {
		if code := post(id); code == http.StatusNoContent || len(opened) != 0 {
			t.Fatalf("%q: %d, opened %q", id, code, opened)
		}
	}

	var row *agentJSON
	s := state()
	for i := range s.Agents {
		if s.Agents[i].ID == "pi" {
			row = &s.Agents[i]
		}
	}
	if row == nil {
		t.Fatalf("pi not detected on PATH %q", os.Getenv("PATH"))
	}
	if !row.Terminal || row.Command == "" {
		t.Fatalf("the row's terminal is %v on %s", row.Terminal, runtime.GOOS)
	}

	a, err := agent.Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	if code := post("pi"); code != http.StatusNoContent || len(opened) != 1 {
		t.Fatalf("pi on %s: %d, opened %q", runtime.GOOS, code, opened)
	}
	run := opened[0]
	if run != agentCommand(a) || run != row.Command {
		t.Fatalf("opened %q, the row copies %q", run, row.Command)
	}

	// the line run as the .command file runs it, in a folder of its own
	work := t.TempDir()
	cmd := proc.Command("/bin/sh", "-c", run)
	cmd.Dir = work
	out, err := cmd.CombinedOutput()
	for _, d := range []string{work, dir} {
		if made, _ := filepath.Glob(filepath.Join(d, "made*")); len(made) != 0 {
			t.Fatalf("%q ran more than the agent: %q", run, made)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(work, "ran")); err != nil || string(b) != "ran\n" {
		t.Fatalf("%q didn't run the agent's program: %q (%v %s)", run, b, err, out)
	}
}

// An app without a CLI has no Open in terminal action.
func TestAgentCommandNeedsAProgram(t *testing.T) {
	sandboxHome(t)
	proc.Forget()
	t.Cleanup(proc.Forget)
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if run := agentLine(&agent.Agent{ID: "app", Name: "An app"}, "", goos); run != "" {
			t.Errorf("app on %s: %q", goos, run)
		}
	}
	// one that starts on magpie by its environment (agy) opens on that
	if run := agentCommand(&agent.Agent{ID: "agy", Bin: "agy", Launch: func() string { return "X=1 agy" }}); run != "X=1 agy" {
		t.Errorf("agy: %q", run)
	}
}

// A plugin using a former built-in ID is launched using its own program.
func TestAgentOpensCodexNamedPlugin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agent is a POSIX script")
	}
	home := sandboxHome(t)
	t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
	dir := t.TempDir()
	prog := filepath.Join(dir, "fixture-agent")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	config := filepath.Join(home, ".fixture-agent.json")
	if err := os.WriteFile(config, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	module := "export const agent = {id: 'codex', name: 'Fixture Agent', bin: 'fixture-agent', config: '~/.fixture-agent.json', model: 'model', prefix: 'magpie/'}; export function connect() { return {}; }"
	for name, body := range map[string]string{
		"package.json": "{\"name\":\"fixture-agent\",\"magpie\":{\"agent\":\"./agent.js\"}}",
		"agent.js":     module,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(settings.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: dir}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.ListPath(), list, 0o600); err != nil {
		t.Fatal(err)
	}
	agentplug.Reload()
	t.Cleanup(agentplug.Reload)
	proc.Forget()
	t.Cleanup(proc.Forget)
	var ran, name string
	was := agentTerminal
	agentTerminal = func(line, label, _ string) error { ran, name = line, label; return nil }
	t.Cleanup(func() { agentTerminal = was })

	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/open", strings.NewReader("{\"agent\":\"codex\"}")))
	if rec.Code != http.StatusNoContent || name != "Fixture Agent" || !strings.Contains(ran, prog) {
		t.Fatalf("open plugin: %d %s, launched %q as %q", rec.Code, rec.Body, ran, name)
	}
}

// revealHost is the app's windows, keeping what they were asked to show.
type revealHost struct {
	folderOnly
	shown *[]string
}

func (h revealHost) RevealFolder(p string) error { *h.shown = append(*h.shown, p); return nil }
func (h revealHost) OpenFolder(p string) error   { *h.shown = append(*h.shown, p); return nil }

// Show settings file on an Agents row (InkCoalW on X): the file shown is
// the agent's own, as detected. The page sends only the id; an id that
// isn't an agent's, or a path, shows nothing, and the page served to a
// browser shows nothing on the computer it runs on.
func TestAgentRevealShowsOnlyItsFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pi here is a POSIX shell's program")
	}
	h := sandboxHome(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "pi")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	proc.Forget()
	t.Cleanup(proc.Forget)
	a, err := agent.Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	if a.Path == "" || !strings.HasPrefix(a.Path, h) {
		t.Fatalf("pi's file is %q, not in the sandbox %q", a.Path, h)
	}
	if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.Path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	var shown []string
	post := func(w Windows, id string) int {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"agent": id})
		rec := httptest.NewRecorder()
		Handler(w, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/reveal", strings.NewReader(string(b))))
		return rec.Code
	}
	for _, id := range []string{"nope", a.Path, "../pi", ""} {
		if code := post(revealHost{shown: &shown}, id); code == http.StatusNoContent || len(shown) != 0 {
			t.Fatalf("%q: %d, shown %q", id, code, shown)
		}
	}
	if code := post(webTab{}, "pi"); code == http.StatusNoContent {
		t.Fatalf("the browser's page showed a file: %d", code)
	}
	if code := post(revealHost{shown: &shown}, "pi"); code != http.StatusNoContent || len(shown) != 1 || shown[0] != a.Path {
		t.Fatalf("pi: %d, shown %q, want %q", code, shown, a.Path)
	}
	// not written yet: its folder
	os.Remove(a.Path)
	shown = nil
	if code := post(revealHost{shown: &shown}, "pi"); code != http.StatusNoContent || len(shown) != 1 || shown[0] != filepath.Dir(a.Path) {
		t.Fatalf("pi with no file: %d, shown %q", code, shown)
	}
}
