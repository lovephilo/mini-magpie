package gui

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// forgetLastState is a new run: nothing kept in memory, the file read
// again.
func forgetLastState() {
	lastState.Lock()
	lastState.kept, lastState.read = nil, false
	lastState.Unlock()
}

// #1519: the Agents page draws the state kept from the last read at once
// (?last=1), this run's or the run before's, with the settings as they are
// now; none kept is null, and the settings' secrets never reach the file.
func TestLastKnownState(t *testing.T) {
	h := sandboxHome(t)
	piDir := filepath.Join(h, "pi")
	t.Setenv("PI_CODING_AGENT_DIR", piDir)
	if err := os.MkdirAll(piDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(piDir, "settings.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(lastStatePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal(stateFile{Version: Version, State: stateJSON{Agents: []agentJSON{{ID: "codex"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(lastStatePath()), "agents-state.json"), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	s.GitHubToken = "ghp_secret1519"
	s.Theme = "light"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	forgetLastState()
	t.Cleanup(forgetLastState)
	srv := Handler(nil, nil)
	get := func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	onlyPi := func(st stateJSON) bool { return len(st.Agents) == 1 && st.Agents[0].ID == "pi" }

	if b := get("/api/state?last=1"); b != "null" {
		t.Fatalf("nothing kept yet: want null, got %.200s", b)
	}
	var fresh stateJSON
	json.Unmarshal([]byte(get("/api/state")), &fresh)
	if fresh.Last || !onlyPi(fresh) {
		t.Fatalf("fresh state: last=%v, expected Pi alone", fresh.Last)
	}
	file, err := os.ReadFile(lastStatePath())
	if err != nil {
		t.Fatalf("the read was not kept: %v", err)
	}
	if strings.Contains(string(file), "ghp_secret1519") {
		t.Error("the kept state holds the GitHub token")
	}
	var cached stateFile
	if err := json.Unmarshal(file, &cached); err != nil {
		t.Fatal(err)
	}
	cached.State.Agents = append(cached.State.Agents, agentJSON{ID: "pi@wsl:Ubuntu"})
	file, err = json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lastStatePath(), file, 0o600); err != nil {
		t.Fatal(err)
	}

	// The user changes a setting and restarts with a cache from before the
	// WSL agent rows were retired.
	s = settings.Load()
	s.Theme = "dark"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	forgetLastState()
	var last stateJSON
	json.Unmarshal([]byte(get("/api/state?last=1")), &last)
	if !last.Last || !onlyPi(last) {
		t.Fatalf("last-known state: last=%v, expected Pi alone", last.Last)
	}
	if last.Settings.Theme != "dark" {
		t.Errorf("last-known state's settings are not today's: theme %q", last.Settings.Theme)
	}
	if last.Settings.GitHubToken != "" {
		t.Error("the last-known state sends the GitHub token")
	}

	// another version's is not drawn
	was := Version
	Version = "v-other"
	t.Cleanup(func() { Version = was })
	if b := get("/api/state?last=1"); b != "null" {
		t.Errorf("another version's state was served: %.200s", b)
	}
}
