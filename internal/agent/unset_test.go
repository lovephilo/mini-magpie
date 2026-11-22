package agent

import (
	"path/filepath"
	"testing"
)

// An agent nothing is set on reads as nothing set: every field empty, so the
// tray folds it away under "Show {n} more" with the others at their default
// (willz: Gemini CLI, not installed, stayed up the list as its sign-in read
// as Google when none was chosen).
func TestUnsetAgentsReadEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	for _, a := range All() {
		for _, f := range a.Fields {
			if v := f.Get(); v != "" {
				t.Errorf("%s: %s reads %q with nothing set", a.ID, f.Key, v)
			}
		}
	}
}
