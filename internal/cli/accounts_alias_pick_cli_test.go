package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// StringKe (#4532): the name the user gave an account picks it wherever
// its email does — switch, forget, alias, the pool's --accounts, a cap —
// and is refused when it names two accounts or is another account's
// email, rather than picking one of them by guess.
func TestAccountsAliasPicksTheAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	codexHome := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	active, err := json.Marshal(fixtureCodexAuth("mona@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), active, 0o600); err != nil {
		t.Fatal(err)
	}
	var saved []map[string]any
	for _, user := range []string{"mona", "hubot", "octo"} {
		email := user + "@example.com"
		saved = append(saved, map[string]any{"agent": "codex", "user": email, "on": true, "auth": fixtureCodexAuth(email)})
	}
	b, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(provider.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(provider.Path()), "logins.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
	t.Cleanup(agent.SyncCatalogSettled) // the pool's save syncs the agents' files behind it
	run := func(args ...string) (string, error) {
		t.Helper()
		return said(t, func() error { return accountsCmd(append([]string{"accounts"}, args...)) })
	}
	first := func() string {
		t.Helper()
		for _, l := range provider.Logins("codex") {
			if l.Active {
				return l.User
			}
		}
		return ""
	}
	for _, a := range [][]string{{"hubot@example.com", "Work"}, {"octo@example.com", "Spare"}, {"mona@example.com", "Spare2"}} {
		if _, err := run("alias", "codex", a[0], a[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := run("switch", "codex", "work"); err != nil || first() != "hubot@example.com" {
		t.Fatalf("switch by its name: %v, first %s", err, first())
	}
	if out, err := run("alias", "codex", "Work"); err != nil || !strings.Contains(out, "Work") {
		t.Fatalf("alias by its name: %v %q", err, out)
	}
	// a name two accounts have
	if _, err := run("alias", "codex", "Spare2", "Spare"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("switch", "codex", "spare"); err == nil || !strings.Contains(err.Error(), "2 accounts") || first() != "hubot@example.com" {
		t.Fatalf("a name of two accounts was taken: %v, first %s", err, first())
	}
	// a name that is another account's own
	if _, err := run("alias", "codex", "octo@example.com", "mona@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("switch", "codex", "mona@example.com"); err == nil || !strings.Contains(err.Error(), "the email of mona@example.com") || first() != "hubot@example.com" {
		t.Fatalf("a name that is another account's was taken: %v, first %s", err, first())
	}
	if _, err := run("alias", "codex", "octo@example.com", "Third"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("switch", "codex", "THIRD"); err != nil || first() != "octo@example.com" {
		t.Fatalf("switch by its new name: %v, first %s", err, first())
	}
	// the pool's --accounts takes the name too
	if _, err := said(t, func() error { return poolCmd([]string{"codex", "--accounts", "third,Work"}) }); err != nil {
		t.Fatalf("pool --accounts by names: %v", err)
	}
	var on []string
	for _, l := range provider.Logins("codex") {
		if l.On {
			on = append(on, l.User)
		}
	}
	if strings.Join(on, ",") != "octo@example.com,hubot@example.com" {
		t.Fatalf("pool by names: on %v", on)
	}
	// and a cap, as every account setting by a ref does (accountRef)
	if _, err := said(t, func() error { return accountCapCmd([]string{"codex", "work", "50"}) }); err != nil {
		t.Fatalf("account-cap by its name: %v", err)
	}
	if got := provider.AccountCapsOf("codex", "hubot@example.com").All; got != 50 {
		t.Fatalf("account-cap by its name: hubot's cap is %d", got)
	}
	if _, err := said(t, func() error { return poolCmd([]string{"codex", "--accounts", "spare"}) }); err == nil {
		t.Fatal("pool --accounts took a name of two accounts")
	}
}
