package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

func telemetryHome(t *testing.T, file, body string) (home, path string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("QWEN_HOME", "")
	path = filepath.Join(home, file)
	if body != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home, path
}

func jsonAt(t *testing.T, path, key string) (any, bool) {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(readFile(path)), &doc); err != nil {
		t.Fatalf("%v:\n%s", err, readFile(path))
	}
	for _, part := range strings.Split(key, ".") {
		m, ok := doc.(map[string]any)
		if !ok {
			return nil, false
		}
		if doc, ok = m[part]; !ok {
			return nil, false
		}
	}
	return doc, true
}

func telemetryOf(t *testing.T, a *Agent) TelemetryState {
	t.Helper()
	if a.Telemetry == nil {
		t.Fatalf("%s has no telemetry switch", a.ID)
	}
	st, err := a.Telemetry.Get()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// OipsAnthony on X: Settings › Privacy turns off every agent's telemetry,
// over each agent's own row, an agent found later too; off again, each
// agent is back to its own row's choice, and a value of the user's own is
// never written over.
func TestTelemetryAllOff(t *testing.T) {
	_, path := telemetryHome(t, ".pi/agent/settings.json", `{"theme":"dark"}`)
	a := mustFind(t, "pi")
	if err := SetTelemetryAll(true); err != nil {
		t.Fatal(err)
	}
	if !settings.Load().AgentTelemetryOff {
		t.Fatal("the privacy setting was not saved")
	}
	if v, ok := jsonAt(t, path, "enableInstallTelemetry"); !ok || v != false {
		t.Errorf("Pi telemetry was not turned off:\n%s", readFile(path))
	}
	if err := a.SetTelemetry(false); !errors.Is(err, ErrTelemetryAllOff) {
		t.Errorf("Pi's own control turned telemetry back on: %v", err)
	}
	if err := SetTelemetryAll(false); err != nil {
		t.Fatal(err)
	}
	if settings.Load().AgentTelemetryOff {
		t.Error("the privacy setting is still on")
	}
	if _, ok := jsonAt(t, path, "enableInstallTelemetry"); ok {
		t.Errorf("the global setting left its value:\n%s", readFile(path))
	}
	if v, _ := jsonAt(t, path, "theme"); v != "dark" {
		t.Errorf("Pi's theme changed:\n%s", readFile(path))
	}
	if err := a.SetTelemetry(true); err != nil {
		t.Errorf("Pi's own control remained held: %v", err)
	}
}

// The global control preserves the user’s own choices in Pi’s settings.
func TestTelemetryAllLeavesTheUsersChoice(t *testing.T) {
	for _, c := range []struct {
		name, body string
		refused    bool
	}{
		{"on", `{"enableInstallTelemetry": true}`, true},
		{"off", `{"enableInstallTelemetry": false}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, path := telemetryHome(t, ".pi/agent/settings.json", c.body)
			err := SetTelemetryAll(true)
			if c.refused != (err != nil) || err != nil && !strings.Contains(err.Error(), "Pi") {
				t.Fatalf("turning off telemetry: %v", err)
			}
			if !settings.Load().AgentTelemetryOff || readFile(path) != c.body {
				t.Fatalf("switch on: Pi file = %s", readFile(path))
			}
			if err := SetTelemetryAll(false); err != nil {
				t.Fatal(err)
			}
			if got := readFile(path); got != c.body {
				t.Errorf("switch off: Pi file = %s", got)
			}
		})
	}
}

// An unreadable settings.json is unknown: nothing is turned off by it.
func TestTelemetryAllUnreadableSettings(t *testing.T) {
	home, gpath := telemetryHome(t, ".pi/agent/settings.json", `{}`)
	writeAt(t, settings.Path(), `{"agentTelemetryOff": true`)
	if TelemetryAllOff() {
		t.Fatal("an unreadable settings.json read as on")
	}
	if err := KeepTelemetryOff(pi(home)); err == nil {
		t.Fatal("no error for an unreadable settings.json")
	}
	if readFile(gpath) != `{}` {
		t.Fatalf("written under an unreadable settings.json:\n%s", readFile(gpath))
	}
}
