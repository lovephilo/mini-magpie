package codex

import (
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

func sandboxHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

func TestSettingsCreditsAndReviewFree(t *testing.T) {
	sandboxHome(t)
	if !ChatGPTReviewFree("codex-auto-review", "pro") || ChatGPTReviewFree("codex-auto-review", "free") {
		t.Fatal("ChatGPTReviewFree mismatch")
	}
	if err := SetCreditsMode("Alice@example.com", CreditsLast); err != nil {
		t.Fatalf("SetCreditsMode: %v", err)
	}
	if got := CreditsMode("alice@example.com"); got != CreditsLast || !UsesCreditsLast("alice@example.com") || !UsesCredits("alice@example.com") {
		t.Fatalf("CreditsMode = %q", got)
	}
	if err := SetCredits("alice@example.com", false); err != nil {
		t.Fatalf("SetCredits: %v", err)
	}
	if got := CreditsMode("alice@example.com"); got != CreditsOff || UsesCredits("alice@example.com") {
		t.Fatalf("CreditsMode after off = %q", got)
	}
	if !GoesOnCredits(true, false, "12.5") || GoesOnCredits(true, false, "0") || !GoesOnCredits(false, true, "0") {
		t.Fatal("GoesOnCredits mismatch")
	}
	if err := SetCompactModel("codex/gpt-5.4-mini", nil); err != nil {
		t.Fatalf("SetCompactModel: %v", err)
	}
	if got := CompactModel(settings.Load(), nil); got != "codex/gpt-5.4-mini" {
		t.Fatalf("CompactModel = %q", got)
	}
}

type fakeStatusErr struct {
	code int
	body []byte
}

func (e *fakeStatusErr) Error() string   { return http.StatusText(e.code) }
func (e *fakeStatusErr) HTTPStatus() int { return e.code }
func (e *fakeStatusErr) HTTPBody() []byte {
	return e.body
}

func TestUsageWordsAndRefreshGone(t *testing.T) {
	raw := &fakeStatusErr{code: 403, body: []byte(`<html><title>Just a moment...</title></html>`)}
	got := UsageWords(raw, nil)
	if !errors.Is(got, raw) || !strings.Contains(got.Error(), "Cloudflare") {
		t.Fatalf("UsageWords cloudflare = %v", got)
	}
	if !RefreshGone(401, []byte(`{"error":{"code":"refresh_token_invalidated"}}`)) {
		t.Fatal("expected RefreshGone true for refresh_token_invalidated")
	}
	if RefreshGone(502, []byte(`bad gateway`)) {
		t.Fatal("expected RefreshGone false for 502")
	}
}

func TestResetsWireAndStoreBasics(t *testing.T) {
	sandboxHome(t)
	t1 := "2026-12-01T10:00:00Z"
	t2 := "2026-11-28T10:00:00Z"
	w := ResetsWire{
		AvailableCount: 2,
		Credits: []ResetsWireCredit{
			{ID: "later", Status: "available", ExpiresAt: &t1},
			{ID: "used", Status: "redeemed", ExpiresAt: &t2},
			{ID: "soon", Status: "available", ExpiresAt: &t2},
		},
	}
	if id, _ := w.First(); id != "soon" || !w.Held("soon") || w.Held("used") {
		t.Fatalf("ResetsWire First/Held mismatch: %+v", w)
	}
	each := w.Each()
	if len(each) != 2 || each[0].ID != "soon" || each[1].ID != "later" {
		t.Fatalf("ResetsWire Each = %+v", each)
	}
	if got := (ResetOutcome{Code: "reset", Windows: 2}).Text(); got != "2 windows started again" {
		t.Fatalf("ResetOutcome.Text = %q", got)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("cli_auth_credentials_store = \"auto\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := ReadStoreSetting(dir)
	if err != nil || s.Mode != "auto" {
		t.Fatalf("ReadStoreSetting = %+v, %v", s, err)
	}
	rawJSON := []byte(`{"tokens":{"access_token":"a"}}`)
	decoded, ok := KeychainText([]byte(hex.EncodeToString(rawJSON)))
	if !ok || string(decoded) != string(rawJSON) {
		t.Fatalf("KeychainText = %q, %v", decoded, ok)
	}

	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	until := now.Add(20 * time.Minute)
	if _, ok := SpendExpiringNow([]Window{{Used: 40, Span: 7 * 24 * time.Hour}}, &ResetCredits{Count: 1, Until: &until}, now, false, time.Time{}); !ok {
		t.Fatal("expected SpendExpiringNow true within lead")
	}
}

func TestAsideAndGoneRecords(t *testing.T) {
	stateDir := t.TempDir()
	homeDir := filepath.Join(stateDir, "codex-backup")
	auth := []byte(`{"tokens":{"refresh_token":"rt-1"}}`)
	if err := SetAside(stateDir, homeDir, auth); err != nil {
		t.Fatalf("SetAside: %v", err)
	}
	m, err := ReadAside(stateDir)
	if err != nil || !IsSetAside(homeDir, auth, m) {
		t.Fatalf("IsSetAside false: %+v, %v", m, err)
	}
	SetGone(stateDir, homeDir, homeDir, GoneHash("rt-1"))
	if gone, known := SignInGone(stateDir, homeDir, auth); !gone || !known {
		t.Fatalf("SignInGone = %v, %v; want true, true", gone, known)
	}
}
