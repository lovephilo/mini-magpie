package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentenv"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// copyTree copies the fixtures somewhere the test may change them.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (claude, codex string) {
	dir := t.TempDir()
	claude, codex = filepath.Join(dir, "claude"), filepath.Join(dir, "codex")
	for _, env := range agentenv.Vars {
		t.Setenv(env, "")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("HERMES_HOME", filepath.Join(dir, "hermes"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	// OpenCode and Pi keep nothing here unless a test puts it there
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(dir, "pi"))
	// Cursor's CLI keeps its chats under $XDG_CONFIG_HOME/cursor when set
	t.Setenv("XDG_CONFIG_HOME", "")
	// ZCode, dsh, Cline, Qoder, Grok Build, WorkBuddy and omp keep theirs in
	// the home folder: never the real one's
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	// Alma keeps its chats in the user's config folder: %APPDATA% on Windows
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))
	PriceOf = func(_ settings.Settings, m string) (catalog.Price, bool) {
		switch m {
		case "claude-opus-5-5":
			return catalog.Price{Input: 4, Output: 20, CacheRead: 0.2, CacheWrite: 5}, true
		case "gpt-6-astra":
			return catalog.Price{Input: 10, Output: 50, CacheRead: 1}, true
		}
		return catalog.Price{}, false
	}
	t.Cleanup(func() { PriceOf = priceOf; Reset() })
	Reset()
	return
}

func TestList(t *testing.T) {
	setupMore(t)
	ss := List(0)
	if len(ss) < 2 {
		t.Fatalf("want at least 2 Pi sessions, got %d: %+v", len(ss), ss)
	}
	for _, s := range ss {
		if s.Agent != "pi" {
			t.Errorf("unexpected non-pi session: %+v", s)
		}
	}
}

func TestTitleCut(t *testing.T) {
	long := strings.Repeat("字", 300)
	if got := []rune(title(long)); len(got) != 161 || got[160] != '…' {
		t.Errorf("title not cut: %d", len(got))
	}
}

func TestResumeCommand(t *testing.T) {
	const want = "cd '/work/my project' && pi --session '/sessions/session.jsonl'"
	if got := resumeFor("/work/my project", "/sessions/session.jsonl"); got != want {
		t.Errorf("resume command = %q, want %q", got, want)
	}
}
