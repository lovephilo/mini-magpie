package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// cliHome is groupsHome with every other folder an agent keeps files in
// (XDG_DATA_HOME, XDG_STATE_HOME, Windows' APPDATA) inside its home, so
// that homeFiles sees whatever a command writes, and with the gateway's
// address one nothing answers at. No agent runs: what a command prints
// doesn't gain "restart the Codex app" where Codex is open (and on Windows,
// where anything may be).
func cliHome(t *testing.T) {
	t.Helper()
	groupsHome(t)
	home := os.Getenv("HOME")
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:1")
}

// homeFiles is every folder and file in the test's home, config and cache
// folders, with each file's contents.
func homeFiles(t *testing.T) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, root := range []string{os.Getenv("HOME"), os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_CACHE_HOME")} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				m[p] = "(folder)"
				return nil
			}
			b, err := os.ReadFile(p)
			m[p] = string(b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// filesChanged names what differs between two homeFiles, "" for nothing.
func filesChanged(before, after map[string]string) string {
	var out []string
	for p, b := range before {
		if a, ok := after[p]; !ok {
			out = append(out, "removed "+p)
		} else if a != b {
			out = append(out, "changed "+p+":\n"+a)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			out = append(out, "made "+p)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func writeHomeFile(t *testing.T, rel, s string) string {
	t.Helper()
	p := filepath.Join(os.Getenv("HOME"), rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const piOwnSettings = `{
  "defaultProvider": "xai",
  "defaultModel": "grok-4.6",
  "defaultThinkingLevel": "high",
  "theme": "dark"
}
`

// piOnAdvanced starts Pi on a routing group, with its own settings saved.
func piOnAdvanced(t *testing.T) string {
	t.Helper()
	cliHome(t)
	path := writeHomeFile(t, filepath.Join(".pi", "agent", "settings.json"), piOwnSettings)
	for _, args := range [][]string{{"group", "add", "advanced", "models=b/gpt-5.5"}, {"pi", "group/advanced"}} {
		if _, err := runOut(t, args...); err != nil {
			t.Fatalf("magpie %v: %v", args, err)
		}
	}
	t.Cleanup(agent.SyncCatalogSettled)
	return path
}

// Field names show the current value and are refused as values themselves.
func TestAgentFieldNameShowsIt(t *testing.T) {
	piOnAdvanced(t)
	before := homeFiles(t)
	for _, c := range []struct{ field, prefix string }{
		{"model", "Pi model magpie/group/advanced"},
		{"Model", "Pi model magpie/group/advanced"},
		{"effort", "Pi thinking "},
		{"THINKING", "Pi thinking "},
	} {
		out, err := runOut(t, "pi", c.field)
		if err != nil || !strings.HasPrefix(out, c.prefix) || strings.Count(out, "\n") != 1 {
			t.Errorf("magpie pi %s: %v %q", c.field, err, out)
		}
	}
	for _, field := range []string{"thinking", "THINKING", "effort", "protocol"} {
		out, err := runOut(t, "pi", "model", field)
		if err == nil || !strings.Contains(err.Error(), "is a field of Pi's") || out != "" {
			t.Errorf("magpie pi model %s: %v %q", field, err, out)
		}
	}
	if diff := filesChanged(before, homeFiles(t)); diff != "" {
		t.Fatalf("reading and refusing fields wrote:\n%s", diff)
	}
}

// Every registered agent's fields can be read by key or label. They must
// leave the configuration alone when typed as another field's value.
func TestEveryAgentFieldNameWritesNothing(t *testing.T) {
	cliHome(t)
	writeHomeFile(t, filepath.Join(".pi", "agent", "settings.json"), piOwnSettings)
	installKiloAgent(t, goneAgentSrc)
	if _, err := printed(t, func() error { return run([]string{"groups"}) }); err != nil {
		t.Fatal(err)
	}
	// The account store may create its advisory lock on the first read.
	provider.Logins("codex")
	before := homeFiles(t)
	try := func(args []string, ok func(out string, err error) bool, want string) {
		t.Helper()
		out, err := printed(t, func() error { return run(args) })
		if !ok(out, err) {
			t.Errorf("magpie %s: %v %q, want %s", strings.Join(args, " "), err, out, want)
		}
		if diff := filesChanged(before, homeFiles(t)); diff != "" {
			t.Errorf("magpie %s wrote:\n%s", strings.Join(args, " "), diff)
			before = homeFiles(t)
		}
	}
	for _, a := range agent.All() {
		var names []string
		for _, f := range a.Fields {
			for _, n := range []string{f.Key, f.Label} {
				if !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
		}
		for _, n := range names {
			f := a.Field(n)
			try([]string{a.ID, n}, func(out string, err error) bool {
				return err == nil && strings.HasPrefix(out, a.Name+" "+f.Label+" ") && strings.Count(out, "\n") == 1
			}, "its "+f.Label)
			refused := regexp.MustCompile(`^"[^"]+" is (a field|one field|a switch) of ` + regexp.QuoteMeta(a.Name) + `'s`)
			for _, g := range a.Fields {
				try([]string{a.ID, g.Key, n}, func(out string, err error) bool {
					return err != nil && refused.MatchString(err.Error()) && out == ""
				}, "it refused")
			}
		}
	}
}

// A bare Pi thinking level follows the same routing as its named field.
func TestAgentThinkingLevel(t *testing.T) {
	cliHome(t)
	path := writeHomeFile(t, filepath.Join(".pi", "agent", "settings.json"), piOwnSettings)
	for _, c := range []struct {
		args  []string
		level string
	}{
		{[]string{"pi", "EFFORT", "low"}, "low"},
		{[]string{"pi", "high"}, "high"},
	} {
		out, err := runOut(t, c.args...)
		b, readErr := os.ReadFile(path)
		if err != nil || readErr != nil || !strings.Contains(out, "Pi thinking "+c.level) ||
			!strings.Contains(string(b), `"defaultModel": "grok-4.6"`) || !strings.Contains(string(b), `"defaultThinkingLevel": "`+c.level+`"`) {
			t.Fatalf("magpie %v: %v %q\n%s (%v)", c.args, err, out, b, readErr)
		}
	}
	// An unsupported Philo level must not become a model name.
	path = writeHomeFile(t, filepath.Join(".philo", "magpie.json"), `{"model":"mine/original"}`)
	if _, err := runOut(t, "philo", "high"); err == nil {
		t.Fatal("a model with no effort options accepted high")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != `{"model":"mine/original"}` {
		t.Fatalf("effort shorthand changed the model: %s, %v", b, err)
	}
}

func TestAgentDefaultInAnyCase(t *testing.T) {
	for _, word := range []string{"DEFAULT", "Default"} {
		t.Run(word, func(t *testing.T) {
			path := piOnAdvanced(t)
			out, err := runOut(t, "pi", "effort", word)
			b, readErr := os.ReadFile(path)
			if err != nil || readErr != nil || !strings.Contains(out, "Pi thinking default") || strings.Contains(string(b), "defaultThinkingLevel") {
				t.Fatalf("magpie pi effort %s: %v %q\n%s (%v)", word, err, out, b, readErr)
			}
			out, err = runOut(t, "pi", word)
			if err != nil || !strings.Contains(out, "disconnected from magpie") {
				t.Fatalf("magpie pi %s: %v %q", word, err, out)
			}
			a, err := agent.Find("pi")
			if err != nil || a.Wired() || a.Field("model").Get() != "xai/grok-4.6" {
				t.Fatalf("Pi didn't return to its original model: %v", err)
			}
		})
	}
}

// Moving a connected Pi to its own model tells the user how to reconnect.
func TestAgentOwnModelSaysItTookMagpieOut(t *testing.T) {
	piOnAdvanced(t)
	out, err := runOut(t, "pi", "xai/grok-4.6")
	if err != nil || !strings.Contains(out, "disconnected from magpie") || !strings.Contains(out, "magpie pi <model>") {
		t.Fatalf("setting Pi's own model: %v %q", err, out)
	}
	out, err = runOut(t, "pi", "xai/grok-4.6")
	if err != nil || strings.Contains(out, "disconnected") {
		t.Fatalf("setting it again: %v %q", err, out)
	}
}
