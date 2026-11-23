package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Retired built-in account commands leave their historical storage intact.
func TestRetiredAccountCommandsLeaveSavedLogins(t *testing.T) {
	groupsHome(t)
	path := filepath.Join(filepath.Dir(provider.Path()), "logins.json")
	const saved = `[
  {"agent":"copilot","user":"mona","seen":"2026-10-05T10:00:00Z","on":true,"auth":{"host":"a.ghe.com","oauth_token":"fixture-a"}},
  {"agent":"copilot","user":"mona@b.ghe.com","seen":"2026-10-06T10:00:00Z","on":true,"auth":{"host":"b.ghe.com","oauth_token":"fixture-b"}}
]`
	if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"accounts", "switch", "copilot", "mona@b.ghe.com"},
		{"accounts", "forget", "copilot", "mona", "--host=a.ghe.com"},
	} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("magpie %v: %v", args, err)
		}
		fileIs(t, path, saved)
	}
}
