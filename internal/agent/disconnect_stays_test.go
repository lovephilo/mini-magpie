package agent

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// agentFiles reads every file under home but magpie's own (its settings,
// stash and caches): what an agent reads its config from.
func agentFiles(t *testing.T, home string) map[string]string {
	t.Helper()
	files := map[string]string{}
	filepath.WalkDir(home, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(home, p)
		if e.IsDir() {
			if rel == filepath.Join(".config", "magpie") || rel == ".cache" {
				return filepath.SkipDir
			}
			return nil
		}
		b, _ := os.ReadFile(p)
		files[rel] = string(b)
		return nil
	})
	return files
}

// A disconnect the user chose stays through magpie's start-up sync, which
// runs at every start and after every update (SyncCatalog): no agent is
// wired again, and none of its files changes.
func TestDisconnectStaysThroughSync(t *testing.T) {
	home := pluggedHome(t, aiderSrc)
	for _, a := range All() {
		if a.Launch != nil || a.Native != nil || len(a.Fields) == 0 {
			continue
		}
		t.Run(a.ID, func(t *testing.T) {
			if _, err := a.ConnectHow(); err != nil {
				t.Skip("can't be connected here:", err)
			}
			if !a.Wired() {
				t.Skip("not wired by Connect here")
			}
			if err := a.Disconnect(); err != nil {
				t.Fatal(err)
			}
			if a.Wired() {
				t.Fatal("still wired after Disconnect")
			}
			before := agentFiles(t, home)
			for i := 0; i < 2; i++ {
				SyncCatalog()
				if a.Wired() || a.FailingOver != nil && a.FailingOver() {
					t.Fatalf("sync %d wired it again", i)
				}
			}
			after := agentFiles(t, home)
			for p, b := range before {
				if after[p] != b {
					t.Errorf("sync changed %s:\n--- after Disconnect\n%s\n--- after sync\n%s", p, b, after[p])
				}
			}
			for p := range after {
				if _, ok := before[p]; !ok {
					t.Errorf("sync wrote %s", p)
				}
			}
		})
	}
}

// codexChatGPTAuth is a Codex auth.json signed in to ChatGPT as email.
func codexChatGPTAuth(email, acct string) map[string]any {
	claims := func(m map[string]any) string {
		b, _ := json.Marshal(m)
		return "h." + base64.RawURLEncoding.EncodeToString(b) + ".s"
	}
	return map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{
		"id_token":      claims(map[string]any{"email": email}),
		"access_token":  claims(map[string]any{"exp": time.Now().Add(time.Hour).Unix()}),
		"refresh_token": "r-" + acct, "account_id": acct}}
}
