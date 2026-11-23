package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func fixtureCodexAuth(email string) map[string]any {
	return map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{
		"id_token":      importJWT(map[string]any{"email": email, "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus"}}),
		"access_token":  importJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()}),
		"refresh_token": "fixture-refresh-" + email, "account_id": "fixture-" + email,
	}}
}

// Run the public command in a fresh process with a fake ChatGPT account,
// a loopback usage endpoint, and a quota snapshot from a previous process.
func TestAccountsCachedReading(t *testing.T) {
	if mode := os.Getenv("MAGPIE_TEST_ACCOUNTS_READING"); mode != "" {
		provider.CodexBase = os.Getenv("MAGPIE_TEST_ACCOUNTS_URL") + "/backend-api/codex"
		args := []string{"accounts", "codex"}
		if strings.HasSuffix(mode, "json") {
			args = append(args, "--json")
		}
		if err := run(args); err != nil {
			t.Fatal(err)
		}
		os.Exit(0)
	}
	for _, mode := range []string{"cached-text", "cached-json", "fresh-text", "fresh-json"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			config := filepath.Join(home, ".config", "magpie")
			at := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
			reset := at.Add(5 * time.Hour)
			write := func(path string, value any) {
				t.Helper()
				b, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			const email = "a@example.com"
			write(filepath.Join(home, ".codex", "auth.json"), fixtureCodexAuth(email))
			write(filepath.Join(config, "quotas.json"), map[string]any{"codex/" + email: map[string]any{
				"at": at, "quota": provider.SubscriptionQuota{Provider: "codex", User: email, Windows: []provider.QuotaWindow{{Name: "5 hours", Used: 100, ResetsAt: &reset}}},
			}})
			cached := strings.HasPrefix(mode, "cached")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/backend-api/wham/usage":
					if r.Header.Get("chatgpt-account-id") != "fixture-"+email || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
						t.Error("usage asked without the fixture account")
					}
					if cached {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					io.WriteString(w, `{"plan_type":"plus","rate_limit":{"allowed":true,"primary_window":{"used_percent":25,"limit_window_seconds":18000,"reset_after_seconds":3600}}}`)
				case "/backend-api/codex/models":
					io.WriteString(w, `{"models":[]}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(self, "-test.run=^TestAccountsCachedReading$")
			// A minimal environment prevents discovering real sign-ins or tools.
			cmd.Env = []string{"MAGPIE_TEST_ACCOUNTS_READING=" + mode, "MAGPIE_TEST_ACCOUNTS_URL=" + server.URL, "HOME=" + home, "USERPROFILE=" + home,
				"XDG_CONFIG_HOME=" + filepath.Dir(config), "XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
				"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"), "XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
				"APPDATA=" + filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA=" + filepath.Join(home, "AppData", "Local"),
				"CODEX_HOME=" + filepath.Join(home, ".codex"), "PATH=" + home,
				"SystemRoot=" + os.Getenv("SystemRoot"), "USER=magpie-test", "NO_COLOR=1",
				// so that the binary keeps this home instead of a sandbox of its own
				testenv.Marker + "=" + os.Getenv(testenv.Marker),
				"TMP=" + os.Getenv("TMP"), "TEMP=" + os.Getenv("TEMP"), "TMPDIR=" + os.Getenv("TMPDIR")}
			out, err := cmd.Output()
			if err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					t.Fatalf("accounts: %v: %s\n%s", err, out, exit.Stderr)
				}
				t.Fatal(err)
			}
			if strings.HasSuffix(mode, "json") {
				var rows []struct {
					AsOf    *time.Time           `json:"asOf"`
					Windows []provider.QuotaSpan `json:"windows"`
				}
				if err := json.Unmarshal(out, &rows); err != nil || len(rows) != 1 || len(rows[0].Windows) != 1 {
					t.Fatalf("accounts JSON: %s (%v)", out, err)
				}
				q := rows[0]
				if cached {
					if q.AsOf == nil || !q.AsOf.Equal(at) || q.Windows[0].Used != 100 || q.Windows[0].ResetsAt == nil || !q.Windows[0].ResetsAt.Equal(reset) {
						t.Fatalf("dated historical reading lost: %s", out)
					}
				} else if q.AsOf != nil || q.Windows[0].Used != 25 {
					t.Fatalf("fresh reading still marked cached: %s", out)
				}
			} else if cached {
				for _, want := range []string{"100%", "as of", "(cached)"} {
					if !strings.Contains(string(out), want) {
						t.Errorf("accounts missing %q: %s", want, out)
					}
				}
			} else if !strings.Contains(string(out), "25%") || strings.Contains(string(out), "(cached)") {
				t.Fatalf("fresh accounts output: %s", out)
			}
		})
	}
}

func TestQuotaReadingCellSaysWhenACachedResetPassed(t *testing.T) {
	at := time.Now().Add(-2 * time.Hour)
	reset := at.Add(time.Hour)
	got := quotaReadingCell(&at, nil, []quotaSpan{{Name: "5 hours", Used: 100, ResetsAt: &reset}})
	for _, want := range []string{"as of", "(cached)", "expired window", "current allowance unknown"} {
		if !strings.Contains(got, want) {
			t.Errorf("cached reading missing %q: %s", want, got)
		}
	}
}

func TestUntilShort(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Minute:                  "now",
		45 * time.Minute:              "45m",
		2*time.Hour + 13*time.Minute:  "2h13m",
		76*time.Hour + 30*time.Minute: "3d4h",
	} {
		if got := untilShort(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestQuotaCell(t *testing.T) {
	// a fixed now, so the reset reads the same day whenever the test runs
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local)
	at := now.Add(2*time.Hour + 13*time.Minute + 30*time.Second)
	got := quotaCell(quotaSpan{Name: "5 hours", Used: 42, ResetsAt: &at}, now)
	if !strings.HasPrefix(got, "5h 42%") || !strings.Contains(got, "↻2h13m 14:13") {
		t.Fatalf("%q", got)
	}
	// a reset on the next day reads "tomorrow" against the same now
	next := now.Add(14*time.Hour + 13*time.Minute + 30*time.Second)
	if got := quotaCell(quotaSpan{Name: "7 days", Used: 42, ResetsAt: &next}, now); !strings.Contains(got, "↻14h13m tomorrow 02:13") {
		t.Fatalf("tomorrow: %q", got)
	}
	// a pool's own window comes in named with its pool (PooledWindows) and
	// reads compactly, without the " · "
	pooled := quotaCell(quotaSpan{Name: "Gemini · 7 days", Pool: "Gemini", Used: 80}, now)
	if !strings.HasPrefix(pooled, "Gemini 7d 80%") {
		t.Fatalf("pooled: %q", pooled)
	}
	// a window with no cap says so, not 0% (#1547)
	if got := quotaCell(quotaSpan{Name: "Limit", Unlimited: true}, now); got != "Limit unlimited" {
		t.Fatalf("unlimited: %q", got)
	}
	// a plugin's row of text alone is its text, not 0% (its used 0)
	if got := quotaCell(quotaSpan{Name: "积分余额", Display: "1,234 积分", Text: true}, now); got != "积分余额 1,234 积分" {
		t.Fatalf("text: %q", got)
	}
	// and the status line's cell too
	if got := provider.StatuslineCard(provider.Quota{Provider: "autoclaw-plugin", Windows: []provider.QuotaSpan{{Name: "积分余额", Display: "1,234 积分", Text: true}, {Name: "5 hours", Used: 40}}}, now); got != "autoclaw-plugin 积分余额 1,234 积分 5h 40%" {
		t.Fatalf("status line: %q", got)
	}
	// a wallet's balance is its figure in its unit, not 0% (#3950)
	bal := 6291.0
	if got := quotaCell(quotaSpan{Name: "积分", Balance: &bal, Unit: "积分"}, now); got != "积分 6,291 积分 left" {
		t.Fatalf("balance: %q", got)
	}
	if got := provider.StatuslineCard(provider.Quota{Provider: "magicrew-plugin", Windows: []provider.QuotaSpan{{Name: "Wallet", Balance: &bal, Unit: "积分"}}}, now); got != "magicrew-plugin Wallet 6,291 积分 left" {
		t.Fatalf("status line balance: %q", got)
	}
	for b, want := range map[float64]string{0: "0 pts left", 1234567.5: "1,234,567.5 pts left", 12.345: "12.35 pts left"} {
		if got := provider.BalanceText(b, "pts"); got != want {
			t.Errorf("BalanceText(%v): %q, want %q", b, got, want)
		}
	}
}

// accountRows shows a pool's own windows in place of its models', as the
// usage page does; reverting it to the raw per-model windows fails here.
func TestAccountRowsPoolsAntigravity(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	reset := now.Add(48 * time.Hour)
	five, week := 5*time.Hour, 7*24*time.Hour
	provider.LoginUsageVia(func(context.Context, string) map[string]provider.SubscriptionQuota {
		return map[string]provider.SubscriptionQuota{"u@x.com": {
			Provider: "antigravity", Name: "Antigravity", User: "u@x.com",
			Windows: []provider.QuotaWindow{
				{Name: "Gemini 3 Flash", Model: "gemini-3-flash", Family: "Gemini", Pool: "Gemini", Used: 85, ResetsAt: &reset},
				{Name: "Gemini 3.1 Pro (High)", Model: "gemini-3.1-pro-high", Family: "Gemini", Pool: "Gemini", Used: 85, ResetsAt: &reset},
				{Name: "Claude Opus 4.6 (Thinking)", Model: "claude-opus-4-6-thinking", Family: "Claude", Pool: "Claude & GPT", Used: 90},
				{Name: "GPT-OSS 120B (Medium)", Model: "gpt-oss-120b-medium", Family: "GPT-OSS", Pool: "Claude & GPT", Used: 90},
				{Name: "7 days", Pool: "Gemini", Span: week, Aside: true, Used: 85, ResetsAt: &reset},
				{Name: "5 hours", Pool: "Gemini", Span: five, Aside: true, Used: 95, ResetsAt: &reset},
				{Name: "7 days", Pool: "Claude & GPT", Span: week, Aside: true, Used: 90, ResetsAt: &reset},
				{Name: "5 hours", Pool: "Claude & GPT", Span: five, Aside: true, Used: 90, ResetsAt: &reset},
			},
		}}
	})
	t.Cleanup(func() { provider.LoginUsageVia(nil) })
	rows := accountRows([]provider.Login{{Agent: "antigravity", User: "u@x.com", Active: true, On: true}}, now)
	if len(rows) != 1 {
		t.Fatalf("%d rows", len(rows))
	}
	var names []string
	for _, w := range rows[0].Windows {
		names = append(names, w.Name)
	}
	if strings.Join(names, ",") != "Gemini · 7 days,Gemini · 5 hours,Claude & GPT · 7 days,Claude & GPT · 5 hours" {
		t.Fatalf("windows %v", names)
	}
}

// A ChatGPT account's credits are in its row beside its windows, as on the
// usage page and in magpie quota.
func TestAccountRowsTellCredits(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	provider.LoginUsageVia(func(context.Context, string) map[string]provider.SubscriptionQuota {
		return map[string]provider.SubscriptionQuota{"me@example.com": {
			Provider: "codex", Name: "Codex", User: "me@example.com", Balance: "1.2K credits",
			Windows: []provider.QuotaWindow{{Name: "5 hours", Used: 100}, {Name: "7 days", Used: 40}},
		}}
	})
	t.Cleanup(func() { provider.LoginUsageVia(nil) })
	rows := accountRows([]provider.Login{{Agent: "codex", User: "Me@example.com", Active: true, On: true}}, now)
	if len(rows) != 1 || rows[0].Balance != "1.2K credits" || len(rows[0].Windows) != 2 {
		t.Fatalf("%+v", rows)
	}
}
