package backup

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// The sign-ins go in a backup only when the user asks (qianxunji and
// curtinp118 on Discord: a VPS restored from a backup had to sign in to
// every subscription again), sealed with the passphrase, and come out on
// another computer signed in.

func signInsHere(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, p := range []string{filepath.Join(settings.Dir(), "logins.json"), plugin.AuthPath()} {
		b, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func TestExportCarriesSignInsWhenAskedSealed(t *testing.T) {
	home(t)
	appdir.UseExecutable("")
	subscriptionMachine(t)

	b, err := Collect(true, "test")
	if err != nil {
		t.Fatal(err)
	}
	if b.SignIns != nil {
		t.Fatal("sign-ins in a backup no one asked them in")
	}
	if err := WithSignIns(&b); err != nil {
		t.Fatal(err)
	}
	for _, s := range signInSecrets() {
		if !strings.Contains(carried(t, b), s) {
			t.Errorf("asked for, %q isn't in the backup", s)
		}
	}
	if where := whereSignInIs(t, b, fixtureClaudeRefresh); where != "" {
		t.Errorf("a retired built-in sign-in was carried in %s", where)
	}
	sealed, err := Seal(b, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range signInSecrets() {
		if strings.Contains(string(sealed), s) {
			t.Fatalf("%q in the clear in the sealed file", s)
		}
	}

	// a new computer (the VPS): signed in once it is put back
	home(t)
	appdir.UseExecutable("")
	got, err := Open(sealed, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Restore(got, All)
	if err != nil {
		t.Fatal(err)
	}
	if r.SignIns == nil || r.SignIns.Added != 5 {
		t.Fatalf("result: %+v", r.SignIns)
	}
	here := signInsHere(t)
	for _, s := range signInSecrets() {
		if !strings.Contains(here, s) {
			t.Errorf("%q isn't signed in here after the restore", s)
		}
	}

	if strings.Contains(here, fixtureClaudeRefresh) {
		t.Error("a retired built-in sign-in was restored")
	}

	// left out of the restore when asked
	home(t)
	appdir.UseExecutable("")
	parts := All
	parts.SignIns = false
	if r, err := Restore(got, parts); err != nil || r.SignIns != nil {
		t.Fatal(r.SignIns, err)
	}
	for _, s := range signInSecrets() {
		if strings.Contains(signInsHere(t), s) {
			t.Errorf("sign-in %q was put in a restore that left them out", s)
		}
	}
}

// A live Codex sign-in supplies the freshest credentials. It is restored
// into Codex only where Codex is signed out, never over another sign-in.
func TestExportRestoresLiveCodexOnlyWhenSignedOut(t *testing.T) {
	home(t)
	appdir.UseExecutable("")
	codexDir := filepath.Join(os.Getenv("HOME"), ".codex")
	if err := os.MkdirAll(codexDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	idClaims := `{"email":"live@example.com","https://api.openai.com/auth":{"chatgpt_account_id":"workspace"}}`
	idToken := "h." + base64.RawURLEncoding.EncodeToString([]byte(idClaims)) + ".sig"
	auth := func(access, refreshed string) map[string]any {
		return map[string]any{"auth_mode": "chatgpt", "last_refresh": refreshed,
			"tokens": map[string]any{"id_token": idToken, "account_id": "workspace", "access_token": access, "refresh_token": "live-refresh"}}
	}
	writeJSON(t, filepath.Join(settings.Dir(), "logins.json"), []map[string]any{{
		"agent": "codex", "user": "live@example.com", "auth": auth("old-access", "2026-09-01T12:00:00Z"),
	}})
	writeJSON(t, filepath.Join(codexDir, "auth.json"), auth("live-access", "2026-09-02T12:00:00Z"))

	b, err := Collect(true, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := WithSignIns(&b); err != nil {
		t.Fatal(err)
	}
	if b.SignIns == nil || b.SignIns.Codex == "" || !strings.Contains(carried(t, b), "live-access") || strings.Contains(carried(t, b), "old-access") {
		t.Fatalf("the live Codex sign-in was not collected: %+v", b.SignIns)
	}
	sealed, err := Seal(b, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "live-access") || strings.Contains(string(sealed), "live-refresh") {
		t.Fatal("the Codex credentials are clear in the sealed backup")
	}
	b, err = Open(sealed, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}

	home(t)
	appdir.UseExecutable("")
	result, err := Restore(b, All)
	if err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(os.Getenv("HOME"), ".codex", "auth.json")
	restored, err := os.ReadFile(authPath)
	if err != nil || result.SignIns == nil || !result.SignIns.Codex || !strings.Contains(string(restored), "live-access") {
		t.Fatalf("Codex not signed in on a new computer: %+v %v %s", result.SignIns, err, restored)
	}

	home(t)
	appdir.UseExecutable("")
	authPath = filepath.Join(os.Getenv("HOME"), ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		t.Fatal(err)
	}
	const existing = `{"auth_mode":"chatgpt","tokens":{"access_token":"existing-access","refresh_token":"existing-refresh"}}`
	if err := os.WriteFile(authPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = Restore(b, All)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(authPath)
	if err != nil || result.SignIns == nil || result.SignIns.Codex || string(kept) != existing {
		t.Fatalf("an existing Codex sign-in was changed: %+v %v %s", result.SignIns, err, kept)
	}
}

func TestAutoBackupSignInsSealedAndDeduped(t *testing.T) {
	autoHome(t)
	appdir.UseExecutable("")
	signIns(t)
	if err := SaveAuto(AutoConfig{SignIns: true}); err == nil {
		t.Fatal("sign-ins on with no passphrase")
	}
	if err := SaveAuto(AutoConfig{SignIns: true, Passphrase: "pass phrase"}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(autoPath()); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("the setup holding the passphrase is readable by others: %v %v", fi.Mode(), err)
	}
	if v := AutoStatus(); !v.SignIns || !v.Passphrase {
		t.Fatalf("view: %+v", v)
	}
	if raw, _ := json.Marshal(AutoStatus()); strings.Contains(string(raw), "pass phrase") {
		t.Fatal("the passphrase is sent to the page")
	}
	b, err := AutoTick(t0, "test")
	if err != nil || b == nil || !b.SignIns {
		t.Fatal(b, err)
	}
	data, err := os.ReadFile(filepath.Join(AutoDefaultDir(), b.Name))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range signInSecrets() {
		if strings.Contains(string(data), s) {
			t.Fatalf("%q in the clear in the automatic backup", s)
		}
	}
	// a day on, the same: none made. A sign-in renewed: one made
	if b, err := AutoTick(t0.Add(24*time.Hour), "test"); err != nil || b != nil {
		t.Fatal("a backup made with nothing changed", b, err)
	}
	if err := plugin.EditAuth(func(m map[string]json.RawMessage) (bool, error) {
		m[apiPluginID] = json.RawMessage(`{"type":"api","key":"renewed-key"}`)
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	b2, err := AutoTick(t0.Add(48*time.Hour), "test")
	if err != nil || b2 == nil {
		t.Fatal("a renewed sign-in made no backup", b2, err)
	}

	// signed out of everything, then the first one put back
	for _, p := range []string{filepath.Join(settings.Dir(), "logins.json"), plugin.AuthPath()} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	r, _, err := AutoRestore(b.Name, "test")
	if err != nil {
		t.Fatal(err)
	}
	if r.SignIns == nil || r.SignIns.Added != 5 || r.SignInsLocked {
		t.Fatalf("result: %+v locked %v", r.SignIns, r.SignInsLocked)
	}
	here := signInsHere(t)
	for _, s := range signInSecrets() {
		if !strings.Contains(here, s) {
			t.Errorf("%q isn't signed in after the restore:\n%s", s, here)
		}
	}
	if strings.Contains(here, fixtureClaudeRefresh) {
		t.Error("a retired built-in sign-in was restored")
	}

	// another passphrase set since: the backup's sign-ins stay shut, the
	// rest is put back
	if err := SaveAuto(AutoConfig{SignIns: true, Passphrase: "another"}); err != nil {
		t.Fatal(err)
	}
	r, _, err = AutoRestore(b.Name, "test")
	if err != nil || !r.SignInsLocked || r.SignIns != nil {
		t.Fatalf("result: %+v locked %v %v", r.SignIns, r.SignInsLocked, err)
	}
}
