package provider

import (
	"path/filepath"
	"testing"
)

func TestCodexSignedInAccountUsesConfiguredStore(t *testing.T) {
	for _, store := range []string{"file", "keyring", "auto"} {
		t.Run(store, func(t *testing.T) {
			home := signIn(t)
			t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
			codexWorkspaceSignIn(t, home, "me@example.com", "workspace-one", "refresh")
			if store != "file" {
				codexInKeychain(t, home, store)
			}
			if got := CodexSignedInAccount(); got != "workspace-one" {
				t.Fatalf("signed-in account = %q, want workspace-one", got)
			}
			t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
			if got := CodexSignedInAccount(); got != "" {
				t.Fatalf("accounts disabled: signed-in account = %q, want empty", got)
			}
		})
	}
}
