package davsync

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// A subscription left out on one computer stays there, and the server's
// accounts for it pass through unchanged. Other sign-ins still sync, and
// a preview counts no changes to the excluded subscription.
func TestSyncSignInsExcept(t *testing.T) {
	fake := &fakeDAV{files: map[string][]byte{}, etags: map[string]string{}, dirs: map[string]bool{"/dav": true}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Config{URL: srv.URL + "/dav/", User: "me", Password: "pw", Passphrase: "correct horse", SignIns: true}
	noKiro := cfg
	noKiro.SignInsExcept = []string{"kiro"}
	now := func(t *testing.T) {
		t.Helper()
		if err := Now(context.Background()); err != nil {
			t.Fatal(err)
		}
		if v := Status(); v.Error != "" {
			t.Fatal(v.Error)
		}
	}
	file := func() string { return filepath.Join(settings.Dir(), "logins.json") }
	rows := func(t *testing.T) []map[string]any {
		t.Helper()
		var out []map[string]any
		b, err := os.ReadFile(file())
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("logins.json: %v %s", err, b)
		}
		return out
	}
	write := func(t *testing.T, rs []map[string]any) {
		t.Helper()
		if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(rs)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file(), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	codex := func(user, token string, renewed int64) map[string]any {
		return map[string]any{"agent": "codex", "user": user,
			"auth": map[string]any{"auth_mode": "chatgpt", "last_refresh": time.Unix(renewed, 0).UTC().Format(time.RFC3339),
				"tokens": map[string]any{"access_token": token, "refresh_token": "r-" + token}}}
	}
	pluginAuth := func(t *testing.T, key, user, token string, expires int) {
		t.Helper()
		if err := plugin.EditAuth(func(m map[string]json.RawMessage) (bool, error) {
			if token == "" {
				delete(m, key)
				return true, nil
			}
			b, err := json.Marshal(map[string]any{"type": "oauth", "access": token, "refresh": "r-" + token, "expires": expires, "accountId": user})
			if err != nil {
				return false, err
			}
			m[key] = b
			return true, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	here := func(t *testing.T) string {
		t.Helper()
		var out strings.Builder
		for _, path := range []string{file(), plugin.AuthPath()} {
			b, err := os.ReadFile(path)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			out.Write(b)
		}
		return out.String()
	}
	has := func(t *testing.T, who string, want, not []string) {
		t.Helper()
		h := here(t)
		for _, s := range want {
			if !strings.Contains(h, s) {
				t.Fatalf("%s hasn't %q:\n%s", who, s, h)
			}
		}
		for _, s := range not {
			if strings.Contains(h, s) {
				t.Fatalf("%s has %q:\n%s", who, s, h)
			}
		}
	}

	// a syncs all sign-ins; b joins with a ChatGPT account of its own.
	a, b := newComputer(t), newComputer(t)
	a.use(t)
	write(t, []map[string]any{codex("a@x.com", "codex-a", 2000)})
	pluginAuth(t, "kiro", "ka@x.com", "kiro-a", 2000)
	pluginAuth(t, "kiro-plugin", "kpa@x.com", "kiro-plugin-a", 2000)
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)
	b.use(t)
	write(t, []map[string]any{codex("b@x.com", "codex-b", 2000)})
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)
	has(t, "b, joined", []string{"kiro-a", "kiro-plugin-a", "codex-a", "codex-b"}, nil)

	// Excluding kiro also excludes the provider's -plugin id. New Kiro
	// accounts stay on b while a new ChatGPT account goes up.
	if err := Configure(noKiro); err != nil {
		t.Fatal(err)
	}
	if v := Status(); !slices.Equal(v.SignInsExcept, []string{"kiro"}) {
		t.Fatalf("status: %+v", v.SignInsExcept)
	}
	pluginAuth(t, "kiro#b", "kb@x.com", "kiro-b", 3000)
	pluginAuth(t, "kiro-plugin#b", "kpb@x.com", "kiro-plugin-b", 3000)
	write(t, append(rows(t), codex("b2@x.com", "codex-b2", 3000)))
	now(t)
	a.use(t)
	now(t)
	has(t, "a", []string{"kiro-a", "kiro-plugin-a", "codex-b", "codex-b2"}, []string{"kiro-b", "kiro-plugin-b"})

	// a removes one Kiro account and signs in to another. b keeps its own
	// excluded accounts, does not receive the new one, and previews none.
	pluginAuth(t, "kiro", "", "", 0)
	pluginAuth(t, "kiro#c", "kc@x.com", "kiro-c", 4000)
	now(t)
	has(t, "a", []string{"kiro-c"}, []string{"kiro-a"})
	b.use(t)
	p, err := Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.SignIns != 0 {
		t.Fatalf("the preview counts %d sign-ins changing here, Kiro's left out", p.SignIns)
	}
	now(t)
	has(t, "b", []string{"kiro-a", "kiro-b", "kiro-plugin-a", "kiro-plugin-b", "codex-a", "codex-b2"}, []string{"kiro-c"})

	// b's exclusion must not remove the server's accounts for a.
	a.use(t)
	now(t)
	has(t, "a, after b's syncs", []string{"kiro-c", "kiro-plugin-a", "codex-b", "codex-b2"}, []string{"kiro-a", "kiro-b", "kiro-plugin-b"})

	// A setup from before the choice leaves nothing out.
	var old Config
	if err := json.Unmarshal([]byte(`{"url":"x","passphrase":"p","signIns":true}`), &old); err != nil || old.SignInsExcept != nil {
		t.Fatalf("%+v %v", old, err)
	}
}
