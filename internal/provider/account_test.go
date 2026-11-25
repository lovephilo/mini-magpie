package provider

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/codexcat"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	codexpkg "github.com/lovephilo/mini-magpie/internal/provider/codex"
)

// fakeJWT is a token whose payload is the given claims; nobody checks the
// signature, so "sig" will do.
func fakeJWT(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "h." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

func writeFile(t *testing.T, path string, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// signIn writes a Codex and a Copilot login into a temp home.
func signIn(t *testing.T) string {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows: os.UserHomeDir reads this, not HOME
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	exp := float64(time.Now().Add(time.Hour).Unix())
	writeFile(t, filepath.Join(home, ".codex", "auth.json"), map[string]any{
		"auth_mode": "chatgpt",
		"tokens": map[string]any{
			"id_token":      fakeJWT(map[string]any{"email": "me@example.com", "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "pro", "chatgpt_account_id": "acct-1"}}),
			"access_token":  fakeJWT(map[string]any{"exp": exp}),
			"refresh_token": "r", "account_id": "acct-1",
		},
	})
	// Codex lists its models in its own cache; magpie reads that, nothing else.
	writeFile(t, filepath.Join(home, ".codex", "models_cache.json"), map[string]any{
		"models": []any{map[string]any{"slug": "gpt-5.5", "display_name": "GPT-5.5", "visibility": "list", "priority": 1}},
	})
	writeFile(t, filepath.Join(home, ".config", "github-copilot", "apps.json"), map[string]any{
		"github.com:Iv1.x": map[string]any{"user": "octocat", "oauth_token": "gho_x"},
	})
	return home
}

// isolate keeps tests off the machine's own Codex Keychain
// logins and forgets anything a previous test cached.
func isolate(t testing.TB) {
	t.Helper()
	// nor a read a test before it left running, though it isolated nothing
	endReadsOut(t, "before the test")
	// a read this test leaves running ends with it (#3174): registered
	// first, this runs after every other cleanup, with the test's fakes
	// let go
	t.Cleanup(func() { endReadsOut(t, "after the test") })
	// nor Codex's keychain item (#2367): a test's has nothing in it,
	// whatever the system
	oldCodexKeychain, oldCodexHere := codexpkg.ActiveKeychain, codexpkg.KeychainHere
	codexpkg.ActiveKeychain = &fakeKeychain{}
	resetCodexKeychain()
	// a test's keychain answers at once: however loaded the machine, a
	// read isn't taken for one waiting on a prompt
	oldHold := codexpkg.KeychainHold
	codexpkg.KeychainHold = time.Minute
	// nor an account's allowance another test read, which LoginUsage and
	// the Usage page share
	loginUsageCache.Lock()
	loginUsageCache.m, loginUsageCache.pending = nil, nil
	loginUsageCache.Unlock()
	// nor the key balance cards: KeyBalances keeps them
	// a minute, and CachedCards hands them on whatever their age
	ForgetBalances()
	// nor when another test asked a saved account's list
	codexSavedAsked.Lock()
	codexSavedAsked.m = map[string]time.Time{}
	codexSavedAsked.Unlock()
	t.Cleanup(func() {
		codexpkg.ActiveKeychain, codexpkg.KeychainHere = oldCodexKeychain, oldCodexHere
		codexpkg.KeychainHold = oldHold
		resetCodexKeychain()
	})
}

func TestAccountsAreProviders(t *testing.T) {
	signIn(t)
	all := All()
	codex, ok := find(all, "codex")
	if !ok || codex.Account == nil || codex.Account.User != "me@example.com" || codex.Account.Plan != "pro" || !codex.Ready() {
		t.Fatalf("codex: %+v", codex)
	}
	if _, ok := find(all, "copilot"); ok {
		t.Fatal("the Copilot editor's sign-in was listed as a provider")
	}
	var ids []string
	for _, e := range Catalog() {
		ids = append(ids, e.ID)
	}
	if !contains(ids, "codex/gpt-5.5") {
		t.Fatalf("catalog: %v", ids)
	}
	p, model, ok := Resolve("codex/gpt-5.5")
	if !ok || p.ID != "codex" || model != "gpt-5.5" || p.Account == nil {
		t.Fatalf("resolve: %+v %q %v", p, model, ok)
	}

	// picks are the only thing saved; the file never holds the login
	if err := Save(Provider{ID: "codex", Name: "x", Chat: "https://ignored", Key: "ignored", Models: []string{"gpt-5.5"}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(Path())
	if strings.Contains(string(b), "ignored") || !strings.Contains(string(b), `"gpt-5.5"`) {
		t.Fatalf("stored: %s", b)
	}
	codex, _ = find(All(), "codex")
	if len(codex.Exposed()) != 1 || codex.Exposed()[0].ID != "gpt-5.5" || codex.Responses == "" {
		t.Fatalf("picks: %+v", codex.Exposed())
	}
	// removing an account hides it from magpie; adding it back restores
	// it with its picks
	if err := Delete("codex"); err != nil {
		t.Fatal(err)
	}
	if _, ok := find(All(), "codex"); ok {
		t.Fatal("codex still listed after remove")
	}
	if _, _, ok := Resolve("codex/gpt-5.5"); ok {
		t.Fatal("removed codex still resolves")
	}
	if x := Excluded(); len(x) != 1 || x[0].Provider != "codex" || x[0].Agent != "codex" {
		t.Fatalf("excluded: %+v", x)
	}
	// saving its picks again (anything that saves it) keeps it removed
	if err := Save(Provider{ID: "codex", Models: []string{"gpt-5.5"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := find(All(), "codex"); ok || len(Excluded()) != 1 {
		t.Fatal("a save brought a removed codex back")
	}
	// not being reminded of it (#116) keeps it removed, through a save
	if err := QuietAccount("codex"); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "codex", Models: []string{"gpt-5.5"}}); err != nil {
		t.Fatal(err)
	}
	if x := Excluded(); len(x) != 1 || !x[0].Quiet {
		t.Fatalf("quiet: %+v", x)
	}
	if _, ok := find(All(), "codex"); ok {
		t.Fatal("quieting brought codex back")
	}
	// hidden from the Add sheet too (#116): kept through a save, listed
	// there again by untuck, still removed and quiet
	if err := TuckAccount("codex", true); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "codex", Models: []string{"gpt-5.5"}}); err != nil {
		t.Fatal(err)
	}
	if x := Excluded(); len(x) != 1 || !x[0].Quiet || !x[0].Tucked {
		t.Fatalf("tucked: %+v", x)
	}
	if err := TuckAccount("codex", false); err != nil {
		t.Fatal(err)
	}
	if x := Excluded(); len(x) != 1 || !x[0].Quiet || x[0].Tucked {
		t.Fatalf("untucked: %+v", x)
	}
	if err := TuckAccount("codex", true); err != nil {
		t.Fatal(err)
	}
	if err := ShowAccount("codex"); err != nil {
		t.Fatal(err)
	}
	if codex, ok = find(All(), "codex"); !ok || len(codex.Models) != 1 || codex.Account == nil || len(Excluded()) != 0 {
		t.Fatalf("after add back: %+v", codex)
	}
	// removed again, it is reminded of again
	if err := Delete("codex"); err != nil {
		t.Fatal(err)
	}
	if x := Excluded(); len(x) != 1 || x[0].Quiet {
		t.Fatalf("removed again: %+v", x)
	}
	if err := ShowAccount("codex"); err != nil {
		t.Fatal(err)
	}
	codex, _ = find(All(), "codex")
	// only through routing groups holds for an account too
	codex.Unlisted = true
	if err := Save(codex); err != nil {
		t.Fatal(err)
	}
	if codex, _ = find(All(), "codex"); !codex.Unlisted {
		t.Fatal("unlisted lost on an account")
	}
	for _, e := range Catalog() {
		if e.Provider.ID == "codex" {
			t.Fatalf("unlisted account in the catalog: %s", e.ID)
		}
	}
	codex.Unlisted = false
	Save(codex)
	// and so do the image models unticked in its editor (321sssrt on X)
	codex.HiddenDrawers = []string{"gpt-image-2"}
	if err := Save(codex); err != nil {
		t.Fatal(err)
	}
	if codex, _ = find(All(), "codex"); !slices.Equal(codex.HiddenDrawers, []string{"gpt-image-2"}) || !codex.DrawerHidden("gpt-image-2") {
		t.Fatalf("hidden image models lost on an account: %v", codex.HiddenDrawers)
	}
	codex.HiddenDrawers = nil
	Save(codex)

}

const oldChatGPTAPIID = "chatgpt-api"

func TestLegacyNativeAccountsStayDormant(t *testing.T) {
	home := signIn(t)
	claudePath := claudeSignIn(t, home, time.Now().Add(time.Hour))
	claudeAuth, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	writeGeminiLogin(t, "")
	legacy := []savedLogin{
		{Agent: "claude", User: "saved@example.com", Auth: claudeAuth, On: true},
		{Agent: oldChatGPTAPIID, User: "api@example.com", Plan: "plus", Auth: json.RawMessage(`{"clientId":"app_1","access":"saved-access","refresh":"saved-refresh"}`), On: true},
		{Agent: "dimagent", User: "retired@example.com", Auth: json.RawMessage(`{"refreshToken":"old"}`), On: true},
	}
	writeFile(t, loginsPath(), legacy)
	loginsSeenAt.Store(0)
	var ids []string
	for _, p := range Accounts() {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{"codex"}) {
		t.Fatalf("Accounts = %v, want only Codex", ids)
	}
	if ls := Logins(""); len(ls) != 1 || ls[0].Agent != "codex" || !ls[0].Active {
		t.Fatalf("Logins = %+v, want one active Codex account", ls)
	}
	for _, id := range []string{"claude", "copilot", "gemini", "antigravity", oldChatGPTAPIID} {
		if BuiltinSubscription(id) || len(Logins(id)) != 0 || len(LoginUsage(t.Context(), id)) != 0 {
			t.Errorf("legacy subscription %q is available", id)
		}
		if st, err := StartSignIn(id); err == nil {
			CancelSignIn(st.ID)
			t.Errorf("legacy subscription %q can sign in", id)
		}
	}
	if !BuiltinSubscription("codex") {
		t.Error("Codex is missing from the built-in subscription list")
	}
	for _, old := range legacy {
		if err := SetLoginOn(old.Agent, old.User, false); err == nil {
			t.Errorf("turned off an unregistered %s account", old.Agent)
		}
		if err := SwitchLogin(old.Agent, old.User); err == nil {
			t.Errorf("switched to an unregistered %s account", old.Agent)
		}
		if err := ForgetLogin(old.Agent, old.User); err == nil {
			t.Errorf("forgot an unregistered %s account", old.Agent)
		}
	}
	if rs := RenewLogins(t.Context(), 0); len(rs) != 0 {
		t.Fatalf("renewed an ineligible login: %+v", rs)
	}
	if err := SetOff("codex", true); err != nil {
		t.Fatal(err)
	}
	if qs := fetchSubscriptionUsage(t.Context()); len(qs) != 0 {
		t.Fatalf("read legacy subscription usage: %+v", qs)
	}
	var stored []savedLogin
	if !readJSON(loginsPath(), &stored) {
		t.Fatal("failed reading logins.json")
	}
	for _, old := range legacy {
		if !slices.ContainsFunc(stored, func(l savedLogin) bool {
			return l.Agent == old.Agent && l.User == old.User && l.On && sameAuth(l.Auth, old.Auth)
		}) {
			t.Errorf("lost the stored %s account", old.Agent)
		}
	}
}

func TestLegacyLoginFieldsSurviveCodexWrite(t *testing.T) {
	signIn(t)
	legacy := map[string]any{
		"agent": "claude", "user": "old@example.com",
		"auth":      map[string]any{"accessToken": "old-token"},
		"profile":   map[string]any{"emailAddress": "old@example.com", "organizationUuid": "old-org"},
		"accessSku": "old-sku", "project": "old-project", "held": true, "heldAs": "old-owner",
	}
	writeFile(t, loginsPath(), []map[string]any{legacy})
	codex, ok := liveLogin("codex")
	if !ok {
		t.Fatal("missing Codex login")
	}
	if err := writeLogins(upsertLogin(readLogins(), codex)); err != nil {
		t.Fatal(err)
	}
	var stored []map[string]any
	if !readJSON(loginsPath(), &stored) {
		t.Fatal("failed reading logins.json")
	}
	for _, account := range stored {
		if account["agent"] != "claude" {
			continue
		}
		for key, want := range legacy {
			if !reflect.DeepEqual(account[key], want) {
				t.Errorf("legacy field %s = %v, want %v", key, account[key], want)
			}
		}
		return
	}
	t.Fatal("legacy account was removed")
}

func TestSaveKeepsStoredEndpointsWithSubscriptionIDs(t *testing.T) {
	signIn(t)
	writeFile(t, Path(), file{Providers: []Provider{
		{ID: "codex", Name: "Relay", Chat: "https://relay.example/v1", Key: "relay-key", Preset: "deepseek"},
		{ID: "kiro", Name: "Local", Responses: "http://127.0.0.1:12345/v1", Key: "local-key"},
	}})
	for _, id := range []string{"codex", "kiro"} {
		p, err := Find(id)
		if err != nil || p.Account != nil {
			t.Fatalf("%s: want a stored endpoint, got %v", id, err)
		}
		p.Name += " updated"
		if err := Save(*p); err != nil {
			t.Fatal(err)
		}
		got, err := Find(id)
		if err != nil || got.Account != nil || got.Name != p.Name || got.Chat != p.Chat || got.Responses != p.Responses || got.Preset != p.Preset || got.Key != p.Key {
			t.Fatalf("%s: saved endpoint, key, or preset changed: %v", id, err)
		}
		added := *p
		added.Key += "-different"
		newID, err := Add(added)
		if err != nil || newID != id+"-2" {
			t.Fatalf("Add beside %s: %q, %v", id, newID, err)
		}
	}
}

// endReadsOut waits for the allowance and usage reads a test left running
// (readsOut). Left to run on, one reads the sign-in in the next test's
// home before that test has written it, and caches that there is none:
// TestClaudeAccountServesModelsListedSinceItsFetch found no Claude
// account, under load only, after TestClaudeAllSignedOutStaysListed's
// InUseLogin left its Allowances read past firstWait (#3174).
func endReadsOut(t testing.TB, when string) {
	t.Helper()
	deadline := time.After(time.Minute) // a read gives up after 30s
	for {
		readsOut.Lock()
		n, idle := readsOut.n, readsOut.idle
		readsOut.Unlock()
		if n == 0 {
			return
		}
		select {
		case <-idle:
		case <-deadline:
			t.Errorf("%d allowance or usage reads still ran a minute %s", n, when)
			return
		}
	}
}

// claudeSignIn writes a Claude Code OAuth login into a temp home.
func claudeSignIn(t *testing.T, home string, expiry time.Time) string {
	t.Helper()
	path := filepath.Join(home, ".claude", ".credentials.json")
	writeFile(t, path, map[string]any{
		"claudeAiOauth": map[string]any{
			"accessToken": "sk-ant-oat01-old", "refreshToken": "sk-ant-ort01-old",
			"expiresAt": expiry.UnixMilli(), "subscriptionType": "max",
			"scopes": []string{"user:inference", "user:profile"},
		},
		// what magpie must not clobber when it writes a refreshed token back
		"mcpOAuth": map[string]any{"plugin:slack:slack|x": map[string]any{"serverName": "Slack"}},
	})
	return path
}

// claudeHome sets up a temp home with the usual env; the caller adds credentials.
func claudeHome(t *testing.T) string {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Windows finds the home in USERPROFILE
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// a plugin host is this test's HOME's: one an earlier test left up
	// would answer a sign-out in that test's files, not these (#6761), so
	// none is up before, and the one this test starts ends with it
	stopPluginHost()
	t.Cleanup(stopPluginHost)
	return home
}

// stopPluginHost stops a plugin host that is up, so the next call starts
// one under the HOME it is made in.
func stopPluginHost() {
	if plugin.Running() {
		plugin.Restart()
	}
}

// The macOS keychain may return a multiline Codex sign-in as hex.
func TestKeychainText(t *testing.T) {
	plain := []byte(`{"tokens":{"access_token":"a"}}`)
	indented := []byte("{\n\t\"tokens\": {\"access_token\": \"a\"}\n}")
	if b, wasHex := keychainText([]byte(hex.EncodeToString(indented))); !wasHex || string(b) != string(indented) {
		t.Fatalf("hex JSON was not decoded: %q (%v)", b, wasHex)
	}
	if b, wasHex := keychainText(plain); wasHex || string(b) != string(plain) {
		t.Fatal("plain JSON changed")
	}
	if _, wasHex := keychainText([]byte("abcd")); wasHex {
		t.Fatal("hex that isn't JSON taken")
	}
}

// CodexSignInPlan reads the plan from Codex's own sign-in, and codexcat
// asks it there (the auto-review default on a Free plan, cybercaius).
func TestCodexSignInPlan(t *testing.T) {
	home := signIn(t)
	if got := CodexSignInPlan(); got != "pro" {
		t.Fatalf("plan %q", got)
	}
	if codexcat.CurrentSignInPlan() != "pro" {
		t.Fatal("codexcat doesn't read the sign-in's plan")
	}
	os.Remove(filepath.Join(home, ".codex", "auth.json"))
	if got := CodexSignInPlan(); got != "" {
		t.Fatalf("signed out: plan %q", got)
	}
}
