package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agentenv"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

const (
	fixPiFirst = "pi:0199aaaa-1111-7222-8333-444455556666"
	fixPiOther = "pi:0199cccc-1111-7222-8333-444455556666"
)

// sessionsHome is a sandbox HOME with Pi session fixtures, their models priced,
// dates in UTC.
func sessionsHome(t *testing.T) time.Time {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".local", "share"))
	for _, k := range agentenv.Vars {
		t.Setenv(k, "")
	}
	piDir := filepath.Join(h, ".pi", "agent")
	if err := os.CopyFS(piDir, os.DirFS(filepath.Join("..", "sessions", "testdata", "pi"))); err != nil {
		t.Fatal(err)
	}
	otherDir := filepath.Join(piDir, "sessions", "--work-other--")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	other := strings.Join([]string{
		`{"type":"session","version":3,"id":"0199cccc-1111-7222-8333-444455556666","timestamp":"2026-09-20T10:00:00.000Z","cwd":"/work/other"}`,
		`{"type":"message","id":"e1","parentId":null,"timestamp":"2026-09-20T10:00:01.000Z","message":{"role":"user","content":"Add a README","timestamp":1789898401000}}`,
		`{"type":"message","id":"e2","parentId":"e1","timestamp":"2026-09-20T10:05:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"provider":"openai","model":"gpt-6-astra","usage":{"input":1000,"output":200,"cacheRead":6000,"cacheWrite":0,"totalTokens":7200},"stopReason":"stop","timestamp":1789898700000}}`,
		`{"type":"message","id":"e3","parentId":"e2","timestamp":"2026-09-20T10:05:10.000Z","message":{"role":"assistant","content":[{"type":"text","text":"checked"}],"provider":"anthropic","model":"claude-haiku-4-5-20251001","usage":{"input":50,"output":10,"cacheRead":0,"cacheWrite":0,"totalTokens":60},"stopReason":"stop","timestamp":1789898710000}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(otherDir, "2026-09-20T10-00-00-000Z_0199cccc-1111-7222-8333-444455556666.jsonl"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PI_CODING_AGENT_DIR", piDir)
	testenv.Zone(t, time.UTC)
	oldPrice := sessions.PriceOf
	sessions.PriceOf = func(_ settings.Settings, m string) (catalog.Price, bool) {
		switch m {
		case "claude-opus-5-5":
			return catalog.Price{Input: 4, Output: 20, CacheRead: 0.2, CacheWrite: 5}, true
		case "gpt-6-astra":
			return catalog.Price{Input: 10, Output: 50, CacheRead: 1}, true
		}
		return catalog.Price{}, false
	}
	t.Cleanup(func() {
		sessions.Reset()
		sessions.PriceOf = oldPrice
	})
	sessions.Reset()
	return time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
}

func runSessions(t *testing.T, now time.Time, args ...string) string {
	t.Helper()
	var b bytes.Buffer
	if err := sessionsTo(&b, args, now); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return b.String()
}

func wantAll(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
}

// magpie sessions lists the latest sessions; --days sums them day by day
// with the top models and folders; --model and --folder narrow both.
func TestSessionsCmd(t *testing.T) {
	now := sessionsHome(t)

	list := runSessions(t, now)
	wantAll(t, list, "ago", "Pi", "pi", "Parser refactor", "other", "Add a README", "latest 3")
	if strings.Index(list, "Parser refactor") > strings.Index(list, "Add a README") {
		t.Error("not the latest first")
	}
	if got := runSessions(t, now, "--folder", "other"); strings.Contains(got, "Parser refactor") || !strings.Contains(got, "Add a README") {
		t.Errorf("--folder other:\n%s", got)
	}

	week := runSessions(t, now, "--days", "7")
	wantAll(t, week, "last 7 days", "2026-09-22 – 2026-09-28", "Thu Sep 24", "Mon Sep 28", "models", "claude-opus-5-5", "100%", "folders", "/work/pi")
	if strings.Contains(week, "Sep 20") || strings.Contains(week, "gpt-6-astra") {
		t.Errorf("outside the range:\n%s", week)
	}

	other := runSessions(t, now, "--days=all", "--folder", "/work/other")
	wantAll(t, other, "all time · /work/other", "Sun Sep 20", "gpt-6-astra", "claude-haiku-4-5-20251001", "not priced: claude-haiku-4-5-20251001")
	if strings.Contains(other, "folders") {
		t.Errorf("folders under a folder:\n%s", other)
	}
	astra := runSessions(t, now, "stats", "--days", "all", "--model", "astra")
	wantAll(t, astra, "all time · gpt-6-astra", "active —", "folders", "/work/other")

	var r sessions.Rollup
	if err := json.Unmarshal([]byte(runSessions(t, now, "--days", "today", "--json")), &r); err != nil {
		t.Fatal(err)
	}
	if r.From != "2026-09-28" || len(r.Days) != 1 || r.Spent() != 0 {
		t.Errorf("today: %+v", r)
	}
	var ss []sessions.Session
	if err := json.Unmarshal([]byte(runSessions(t, now, "--json", "--model", "gpt-6-astra")), &ss); err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].Agent != "pi" || ss[0].Resume == "" {
		t.Errorf("--json --model: %+v", ss)
	}

	var b bytes.Buffer
	if err := sessionsTo(&b, []string{"--days", "7", "--model", "nope"}, now); err == nil || !strings.Contains(err.Error(), "claude-opus-5-5") {
		t.Errorf("an unknown model: %v", err)
	}
	if err := sessionsTo(&b, []string{"--days", "week"}, now); err == nil {
		t.Error("--days week taken")
	}
}

// The "%d more with --limit" foot is counted over every session, not over a
// list cut at sessions.Limit.
func TestSessionsMoreCountsTheWholeSet(t *testing.T) {
	now := sessionsHome(t)
	piDir := os.Getenv("PI_CODING_AGENT_DIR")
	proj := filepath.Join(piDir, "sessions", "--work-many--")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	const n = sessions.Limit + 10
	for i := range n {
		id := fmt.Sprintf("%08d-1111-2222-3333-444455556666", i)
		line := fmt.Sprintf(`{"type":"session","version":3,"id":"%s","timestamp":"2026-09-20T10:00:00.000Z","cwd":"/work/many"}`+"\n"+
			`{"type":"message","id":"u","parentId":null,"timestamp":"2026-09-20T10:00:01.000Z","message":{"role":"user","content":"hi %d","timestamp":1789898401000}}`+"\n"+
			`{"type":"message","id":"a","parentId":"u","timestamp":"2026-09-20T10:00:05.000Z","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"provider":"anthropic","model":"claude-opus-5-5","usage":{"input":10,"output":2,"cacheRead":0,"cacheWrite":0,"totalTokens":12},"stopReason":"stop","timestamp":1789898405000}}`+"\n", id, i)
		if err := os.WriteFile(filepath.Join(proj, "2026-09-20T10-00-00-000Z_"+id+".jsonl"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sessions.Reset()

	got := runSessions(t, now, "--limit", "20")
	if !strings.Contains(got, "latest 20") {
		t.Fatalf("the foot of the default:\n%s", got)
	}
	total := 3 + n
	if want := fmt.Sprintf("· %d more with --limit", total-20); !strings.Contains(got, want) {
		t.Errorf("the foot says %q, want %q:\n%s", footOf(got), want, got)
	}
	if got := runSessions(t, now, "--limit", "205"); !strings.Contains(got, "latest 205") {
		t.Errorf("--limit 205:\n%s", got)
	}
}

func footOf(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "with --limit") || strings.Contains(l, "latest ") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

func TestHitRateCountsCacheWrites(t *testing.T) {
	if got := hitRate(sessions.Tokens{Input: 10, CacheRead: 20, CacheWrite: 70}); !strings.Contains(got, "(20% hit)") {
		t.Errorf("hitRate = %q, want 20%%", got)
	}
	if got := hitRate(sessions.Tokens{Input: 300, CacheRead: 77200}); !strings.Contains(got, "(99.6% hit)") {
		t.Errorf("hitRate = %q, want 99.6%%", got)
	}
}
