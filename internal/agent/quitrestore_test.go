package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const quitUserSettings = "{\n  \"theme\": \"dark\",\n  \"defaultProvider\": \"xai\",\n  \"defaultModel\": \"grok-4.6\"\n}\n"
const quitUserModels = "{\n  \"providers\": {\n    \"mine\": {\n      \"baseUrl\": \"http://127.0.0.1:9/v1\",\n      \"api\": \"openai-completions\",\n      \"apiKey\": \"MINE_KEY\",\n      \"models\": [{\"id\": \"m1\"}]\n    }\n  }\n}\n"

// quitHome prepares a Pi and an Agent plugin with their own settings.
func quitHome(t *testing.T) (pi, plugin *Agent, files map[string][]byte) {
	t.Helper()
	pluggedHome(t, aiderSrc)
	pi, plugin = mustFind(t, "pi"), mustFind(t, "aider")
	files = map[string][]byte{
		pi.Path:                              []byte(quitUserSettings),
		filepath.Join(pi.Dir, "models.json"): []byte(quitUserModels),
		plugin.Path:                          []byte("model: openai/gpt-5\nopenai-api-key: fixture-key\n"),
	}
	for path, body := range files {
		writeFile(t, path, string(body))
	}
	for _, a := range []*Agent{pi, plugin} {
		if err := a.Connect(); err != nil || !a.Wired() {
			t.Fatalf("%s: connect: %v", a.ID, err)
		}
	}
	return
}

func sameBytes(t *testing.T, files map[string][]byte) {
	t.Helper()
	for p, want := range files {
		if b, _ := os.ReadFile(p); !bytes.Equal(b, want) {
			t.Fatalf("%s not as it was:\n%s", p, b)
		}
	}
}

// Quitting with the setting on puts every connected agent's files back as
// they were before magpie, byte for byte, leaves no disconnected mark, and
// the next start connects them again.
func TestRestoreOnQuitAndRewireOnStart(t *testing.T) {
	pi, plugin, files := quitHome(t)
	all := []*Agent{pi, plugin}
	ids, err := RestoreOnQuit(all)
	if err != nil || len(ids) != 2 {
		t.Fatalf("restored %v: %v", ids, err)
	}
	for _, a := range all {
		if a.Wired() || a.Disconnected() {
			t.Fatalf("%s: wired %v, disconnected mark %v", a.ID, a.Wired(), a.Disconnected())
		}
	}
	sameBytes(t, files)
	got, err := RewireOnStart(all)
	if err != nil || len(got) != 2 {
		t.Fatalf("rewired %v: %v", got, err)
	}
	for _, a := range all {
		if !a.Wired() || a.Check() != "" {
			t.Fatalf("%s not connected again:\n%s", a.ID, readFile(a.Path))
		}
	}
	// the record is used once
	if again, _ := RewireOnStart(all); len(again) != 0 {
		t.Fatalf("rewired twice: %v", again)
	}
}

// An agent the user disconnected stays disconnected: a quit doesn't touch
// it, and a start doesn't connect it, nor one they disconnected after the
// quit.
func TestRestoreOnQuitLeavesUserDisconnected(t *testing.T) {
	pi, plugin, files := quitHome(t)
	all := []*Agent{pi, plugin}
	if err := plugin.Disconnect(); err != nil {
		t.Fatal(err)
	}
	ids, err := RestoreOnQuit(all)
	if err != nil || len(ids) != 1 || ids[0] != "pi" {
		t.Fatalf("restored %v: %v", ids, err)
	}
	sameBytes(t, files)
	if got, _ := RewireOnStart(all); len(got) != 1 || got[0] != "pi" {
		t.Fatalf("rewired %v", got)
	}
	if plugin.Wired() || !plugin.Disconnected() {
		t.Fatalf("plugin came back: wired %v, mark %v", plugin.Wired(), plugin.Disconnected())
	}
	// disconnected by hand while magpie was closed
	if _, err := RestoreOnQuit(all); err != nil {
		t.Fatal(err)
	}
	stashMark(pi)
	if got, _ := RewireOnStart(all); len(got) != 0 || pi.Wired() {
		t.Fatalf("rewired %v, wired %v", got, pi.Wired())
	}
}

func stashMark(a *Agent) { stash(map[string]string{a.ID + disconnectedKey: "1"}) }

// With nothing restored on quit, a start connects nothing: the setting's
// off behaviour is that a connected agent keeps magpie.
func TestRewireOnStartWithoutRestore(t *testing.T) {
	pi, plugin, _ := quitHome(t)
	if err := plugin.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if got, _ := RewireOnStart([]*Agent{pi, plugin}); len(got) != 0 || plugin.Wired() || !pi.Wired() {
		t.Fatalf("rewired %v", got)
	}
}
