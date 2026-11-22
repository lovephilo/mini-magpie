package provider

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// geminiDir is where the tests place dormant Gemini CLI credentials.
func geminiDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini")
}

func writeGeminiLogin(t *testing.T, env string) {
	t.Helper()
	dir := geminiDir()
	os.MkdirAll(dir, 0o700)
	creds := `{"access_token":"old","refresh_token":"rt-own","expiry_date":1}`
	os.WriteFile(filepath.Join(dir, "oauth_creds.json"), []byte(creds), 0o600)
	os.WriteFile(filepath.Join(dir, "google_accounts.json"), []byte(`{"active":"me@example.com","old":[]}`), 0o600)
	if env != "" {
		os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600)
	}
}

func TestPooledWindowsPartialAggregateKeepsModelFallback(t *testing.T) {
	ws := []QuotaWindow{
		{Name: "Gemini 3 Flash", Model: "gemini-3-flash", Pool: "Gemini", Span: 5 * time.Hour, Used: 40},
		{Name: "7 days", Pool: "Gemini", Span: 7 * 24 * time.Hour, Aside: true, Used: 80},
	}
	got := PooledWindows(ws)
	for _, w := range got {
		t.Logf("name=%q model=%q pool=%q span=%s used=%.0f aside=%v", w.Name, w.Model, w.Pool, w.Span, w.Used, w.Aside)
	}
	if len(got) != 2 {
		t.Fatalf("got %d windows, want the 5h model fallback plus the 7d pool aggregate", len(got))
	}

	model := func(id string, span time.Duration) QuotaWindow {
		return QuotaWindow{Name: id, Model: id, Pool: "Gemini", Span: span}
	}
	five := QuotaWindow{Name: "5 hours", Pool: "Gemini", Span: 5 * time.Hour, Aside: true}
	week := QuotaWindow{Name: "7 days", Pool: "Gemini", Span: 7 * 24 * time.Hour, Aside: true}
	for _, c := range []struct {
		name string
		ws   []QuotaWindow
		want string
	}{
		{"5 hours and week", []QuotaWindow{model("a", 0), model("b", 0), week, five}, "Gemini · 7 days,Gemini · 5 hours"},
		{"week alone", []QuotaWindow{model("a", 0), model("b", 5*time.Hour), week}, "a,b,Gemini · 7 days"},
		{"5 hours alone", []QuotaWindow{model("a", 0), model("b", 0), five}, "Gemini · 5 hours"},
		{"no pool windows", []QuotaWindow{model("a", 0), model("b", 0)}, "a,b"},
	} {
		var names []string
		for _, w := range PooledWindows(c.ws) {
			names = append(names, w.Name)
		}
		if strings.Join(names, ",") != c.want {
			t.Errorf("%s: %v, want %s", c.name, names, c.want)
		}
	}
}

// Antigravity's list is taken as Antigravity gives it (0000FF on Discord:
// Claude Opus 5.5 and Sonnet 5.5 in Antigravity, not in magpie): in its
// picker's order, so a model it adds comes where it puts it, not after
// older ones by id; with the context, output and images it says, so a
// model it adds isn't given those of a model of that name elsewhere
// (Anthropic's 1M for Claude), nor said to see when it doesn't.
