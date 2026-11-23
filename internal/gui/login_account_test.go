package gui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func postLoginAction(h http.Handler, action, id, user string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"agent": id, "user": user})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/login/"+action, strings.NewReader(string(body))))
	return w
}

func TestLoginActionsLeaveRetiredAccountsAlone(t *testing.T) {
	for _, action := range []string{"switch", "forget", "on", "off"} {
		t.Run(action, func(t *testing.T) {
			home := sandboxHome(t)
			const user = "legacy@example.com"
			const login = `[{"agent":"claude","user":"` + user + `","auth":{"setupToken":"fixture-setup-token"}}]`
			const config = `{"model":"sonnet"}`
			logins := filepath.Join(filepath.Dir(provider.Path()), "logins.json")
			settings := filepath.Join(home, ".claude", "settings.json")
			writeAgentTestFile(t, logins, login)
			writeAgentTestFile(t, settings, config)

			w := postLoginAction(Handler(nil, nil), action, "claude", user)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "does not support account management") {
				t.Errorf("/api/login/%s returned %d, want the unsupported account error", action, w.Code)
			}
			for path, want := range map[string]string{logins: login, settings: config} {
				if b, err := os.ReadFile(path); err != nil || string(b) != want {
					t.Errorf("%s changed %s: %v", action, path, err)
				}
			}
		})
	}
}

func TestLoginSwitchUsesChatGPTAccount(t *testing.T) {
	home := sandboxHome(t)
	codex := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	const user = "chatgpt@example.test"
	id := "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"email":"`+user+`"}`)) + ".sig"
	auth := `{"tokens":{"id_token":"` + id + `","access_token":"fixture","refresh_token":"fixture-refresh","account_id":"fixture-account"}}`
	logins := filepath.Join(filepath.Dir(provider.Path()), "logins.json")
	writeAgentTestFile(t, logins, `[{"agent":"codex","user":"`+user+`","auth":`+auth+`}]`)
	writeAgentTestFile(t, filepath.Join(codex, "config.toml"), "cli_auth_credentials_store = \"file\"\n")

	w := postLoginAction(Handler(nil, nil), "switch", "codex", user)
	if w.Code != http.StatusOK {
		t.Fatalf("switch returned %d: %s", w.Code, w.Body)
	}
	if b, err := os.ReadFile(filepath.Join(codex, "auth.json")); err != nil || !strings.Contains(string(b), id) {
		t.Fatalf("switch did not write the selected ChatGPT sign-in: %v", err)
	}
}

func TestLoginSwitchUsesPluginAccounts(t *testing.T) {
	bun := testenv.Bun(t)
	for _, tc := range []struct {
		name, wantID string
		collision    bool
	}{
		{name: "retired provider id", wantID: "claude"},
		{name: "custom provider owns id", wantID: "claude-plugin", collision: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sandboxHome(t)
			writeAgentTestFile(t, catalog.CachePath(), `{"openai":{"id":"openai","models":{"m":{"id":"m"}}}}`)
			catalog.Reset()
			t.Cleanup(catalog.Reset)
			t.Setenv("MAGPIE_BUN", bun)
			t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
			t.Setenv("FAKE_ID", "claude")
			plugin.Settle()
			t.Cleanup(plugin.Settle)
			if tc.collision {
				if err := provider.Save(provider.Provider{ID: "claude", Name: "Custom", Chat: "http://127.0.0.1:1/v1", Key: "custom-key"}); err != nil {
					t.Fatal(err)
				}
			}
			abs, err := filepath.Abs("../plugin/testdata/fake/index.js")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := plugin.Add(t.Context(), abs); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"test-plugin-key-one", "test-plugin-key-two"} {
				if id, err := provider.PluginAPIKey(t.Context(), "claude", 0, nil, key); err != nil || id != tc.wantID {
					t.Fatalf("adding the plugin account gave %q: %v, want %q", id, err, tc.wantID)
				}
			}
			if _, err := plugin.Providers(t.Context()); err != nil {
				t.Fatal(err)
			}
			h := Handler(nil, nil)
			for _, id := range []string{tc.wantID, "plugin:claude"} {
				ls := provider.Logins(id)
				if len(ls) != 2 || !ls[0].Active || ls[1].Active {
					t.Fatalf("want a first and a spare plugin account for %s, got %+v", id, ls)
				}
				user := ls[1].User
				w := postLoginAction(h, "switch", id, user)
				if w.Code != http.StatusOK {
					t.Fatalf("switch for %s returned %d: %s", id, w.Code, w.Body)
				}
				if ls := provider.Logins(id); len(ls) != 2 || !ls[0].Active || ls[0].User != user {
					t.Fatalf("switch for %s did not select %s: %+v", id, user, ls)
				}
			}
		})
	}
}
