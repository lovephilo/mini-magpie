package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// Codex home discovery deduplicates links without resolving every path component.
func TestHomesLookAllocatesLittle(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	for _, p := range []string{".codex/sessions", ".codex-a/sessions", ".codex-b/sessions"} {
		if err := os.MkdirAll(filepath.Join(home, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(home, ".codex"), filepath.Join(home, ".codex-link")); err != nil {
		t.Skip(err)
	}
	if got := CodexHomesIn(home); len(got) != 3 || slices.Contains(got, filepath.Join(home, ".codex-link")) {
		t.Fatalf("CodexHomesIn = %v", got)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if n := testing.AllocsPerRun(20, func() { CodexHomesIn(home) }); n > 120 {
		t.Fatalf("Codex home discovery allocated %.0f times", n)
	}
}
