package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func setupDemoPluginLogins(t *testing.T, id string, auths map[string]map[string]any) {
	t.Helper()
	claudeHome(t)
	t.Setenv("MAGPIE_BUN", "")
	spec := "opencode-" + id + "-auth"
	write := func(name string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(settings.Dir(), name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("plugins.json", map[string]any{"plugins": []map[string]any{{"spec": spec}}})
	write("plugin-auth.json", auths)
	var accts []plugin.Account
	for k, a := range auths {
		accts = append(accts, plugin.Account{Key: k, Type: str(a["type"]), AccountID: str(a["accountId"])})
	}
	plugin.UseCached([]plugin.Provider{{ID: id, Spec: spec, Name: id, SignedIn: true, Accounts: accts,
		Methods: []plugin.Method{{Type: "oauth", Label: "Sign in"}}}})
	t.Cleanup(func() { plugin.UseCached(nil); plugin.Told() })
	oldOwn := pluginOwnUser
	t.Cleanup(func() { pluginOwnUser = oldOwn })
}

func listedLogins(agent string) string {
	var parts []string
	for _, l := range Logins(agent) {
		s := l.User
		if l.Active {
			s = "*" + s
		}
		if l.Own {
			s += " (own)"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ",")
}

func TestRemoveListedAccountLeavesHiddenNamesake(t *testing.T) {
	setupDemoPluginLogins(t, "demo", map[string]map[string]any{
		"demo":        {"type": "oauth", "access": "a", "refresh": "r0", "expires": 0, "accountId": "Demo", "metadata": map[string]any{"cli": true}},
		"demo#l47q19": {"type": "oauth", "access": "b", "refresh": "r", "expires": 0, "accountId": "dev@z"},
	})
	pluginOwnUser = func(id string) string {
		if id == "demo" {
			return "dev@z"
		}
		return ""
	}
	writeFile(t, loginsPath(), []savedLogin{
		{Agent: "plugin:demo", User: "dev@z", Home: "demo", Hidden: hiddenNoMark},
		{Agent: "plugin:demo", User: "dev@z", Home: "demo#l47q19", On: true},
	})
	ls := Logins("demo")
	if len(ls) != 1 || ls[0].Own {
		t.Fatalf("listed %+v, want the one magpie signed in", ls)
	}
	if err := ForgetLogin("demo", ls[0].User); err != nil {
		t.Fatal(err)
	}
	auths := plugin.Auths("demo")
	if _, ok := auths["demo#l47q19"]; ok {
		t.Error("the account removed is still signed in")
	}
	if _, ok := auths["demo"]; !ok {
		t.Error("the hidden own account was signed out in its place")
	}
	hidden := false
	for _, l := range readLogins() {
		if l.Agent == "plugin:demo" {
			if l.Home != "demo" {
				t.Errorf("still saved: %+v", l)
			}
			hidden = hidden || l.Hidden != ""
		}
	}
	if !hidden {
		t.Error("the own account is no longer kept hidden")
	}
	if got := listedLogins("demo"); got != "" {
		t.Errorf("listed after the remove: %q", got)
	}
}

func TestPluginOwnNameKeepsSlotApart(t *testing.T) {
	setupDemoPluginLogins(t, "demo", map[string]map[string]any{
		"demo":        {"type": "oauth", "access": "a", "refresh": "r0", "expires": 0, "accountId": "Demo", "metadata": map[string]any{"cli": true}},
		"demo#l47q19": {"type": "oauth", "access": "b", "refresh": "r", "expires": 0, "accountId": "dev@z"},
	})
	pluginOwnUser = func(id string) string {
		if id == "demo" {
			return "dev@z"
		}
		return ""
	}
	if got := listedLogins("demo"); got != "*dev@z (own),dev@z (l47q19)" {
		t.Fatalf("accounts %s", got)
	}
}

func TestForgetSideLoginTakesTheListedOne(t *testing.T) {
	claudeHome(t)
	writeFile(t, loginsPath(), []savedLogin{
		{Agent: "side", User: "a@x", Hidden: hiddenNoMark},
		{Agent: "side", User: "a@x", Auth: json.RawMessage(`{"t":1}`), On: true},
	})
	usable := func(savedLogin) bool { return true }
	ls := sideLogins("side", "a@x", usable)
	if len(ls) != 1 || ls[0].saved.own() {
		t.Fatalf("listed %+v, want magpie's", ls)
	}
	var gone savedLogin
	if err := forgetSideLogin("side", "a@x", ls, func(l savedLogin) { gone = l }); err != nil {
		t.Fatal(err)
	}
	if len(gone.Auth) == 0 {
		t.Errorf("told of %+v going, not magpie's", gone)
	}
	var left []savedLogin
	for _, l := range readLogins() {
		if l.Agent == "side" {
			left = append(left, l)
		}
	}
	if len(left) != 1 || !left[0].own() || left[0].Hidden == "" {
		t.Errorf("left %+v, want the agent's own, hidden", left)
	}
}
