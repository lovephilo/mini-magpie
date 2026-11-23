package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The preview environment suppresses sign-in reads, including the local
// ChatGPT sign-in that a normal catalog read uses.
func TestDisconnectPreviewReadsNoSignIns(t *testing.T) {
	t.Setenv("MAGPIE_NO_ACCOUNTS", "")
	auth, err := json.Marshal(codexChatGPTAuth("preview@example.com", "acct-preview"))
	if err != nil {
		t.Fatal(err)
	}
	home := syncHome(t)
	writeFile(t, filepath.Join(home, ".codex", "auth.json"), string(auth))
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
	if p, err := provider.Find("codex"); err != nil || p.Account == nil {
		t.Fatalf("the normal process could not read its ChatGPT fixture: %v", err)
	}
	for _, kv := range previewEnv(home, t.TempDir()) {
		if v, ok := strings.CutPrefix(kv, "MAGPIE_NO_ACCOUNTS="); ok {
			t.Setenv("MAGPIE_NO_ACCOUNTS", v)
		}
	}
	provider.ForgetAccounts()
	if _, err := provider.Find("codex"); err == nil {
		t.Fatal("the preview environment still exposed the ChatGPT sign-in")
	}
}
