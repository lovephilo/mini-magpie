package routing

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestOnWallAndRetryAfterCap(t *testing.T) {
	now := time.Now()
	if w := OnWall(now); strings.Contains(w.String(), "m=") {
		t.Fatalf("OnWall retained monotonic reading: %s", w)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	capSec := 30
	if err := settings.Save(settings.Settings{RetryAfterCap: &capSec}); err != nil {
		t.Fatal(err)
	}

	h := http.Header{"Retry-After": {"600"}}
	CapRetryAfter(h, now)
	if got := h.Get("Retry-After"); got != "30" {
		t.Fatalf("Retry-After = %q, want 30", got)
	}
	h2 := http.Header{"Retry-After": {"10"}}
	CapRetryAfter(h2, now)
	if got := h2.Get("Retry-After"); got != "10" {
		t.Fatalf("short Retry-After should not be raised: %q", got)
	}

	rec := httptest.NewRecorder()
	RetryCapped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "900")
		w.WriteHeader(http.StatusTooManyRequests)
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("middleware Retry-After = %q, want 30", got)
	}
}

func TestAuthThrottleAndKeyRouted(t *testing.T) {
	ResetAuthThrottle()
	t.Cleanup(ResetAuthThrottle)
	cur := time.Unix(1_700_000_000, 0)
	SetAuthThrottleClock(func() time.Time { return cur })

	for range AuthFailBurst {
		if over, _ := TooManyAuthFails(); over {
			t.Fatal("throttled inside burst")
		}
	}
	if over, retry := TooManyAuthFails(); !over || retry <= 0 {
		t.Fatalf("expected throttle after burst, over=%v retry=%v", over, retry)
	}
	cur = cur.Add(AuthFailRefill)
	if over, _ := TooManyAuthFails(); over {
		t.Fatal("expected one token refilled")
	}

	g := provider.Group{ID: "g", Routing: provider.Ordered}
	if got := KeyRouted(access.Identity{Routing: access.RoutingSmart}, g); got.Routing != "" {
		t.Fatalf("KeyRouted smart = %q, want empty", got.Routing)
	}
	manual := provider.Group{ID: "m", Routing: provider.Manual}
	if got := KeyRouted(access.Identity{Routing: provider.Ordered}, manual); got.Routing != provider.Manual {
		t.Fatalf("manual group overridden: %q", got.Routing)
	}
}

func TestEffortRefusalAndSideDeadline(t *testing.T) {
	ResetEffortRefusals()
	t.Cleanup(ResetEffortRefusals)

	takes, ok := EffortRefused([]byte(`{"error":{"message":"Unsupported value: 'high' is not supported with the 'gpt-6-luna' model. Supported values are: 'low' and 'medium'."}}`), "high")
	if !ok || strings.Join(takes, ",") != "low,medium" {
		t.Fatalf("EffortRefused = %v, %v", takes, ok)
	}
	p := provider.Provider{ID: "codex", Account: &provider.Account{Agent: "codex", User: "u@example.com"}}
	NoteEffortRefused("codex/u@example.com", "gpt-6-luna", "high", takes)
	if TakesEffort("codex/u@example.com", p, "gpt-6-luna", "high") {
		t.Fatal("account should not take refused effort")
	}
	if !TakesEffort("codex/u@example.com", p, "gpt-6-luna", "medium") {
		t.Fatal("account should take supported effort")
	}

	ctx, cancel := SideDeadline(context.Background(), "search", time.Second, 20*time.Millisecond)
	defer cancel()
	<-ctx.Done()
	code, msg := Canceled(ctx)
	if code == 0 || !strings.Contains(msg, "search") {
		t.Fatalf("Canceled = %d, %q", code, msg)
	}
}

func TestOfflineAndLimitNotices(t *testing.T) {
	ResetOffline()
	t.Cleanup(ResetOffline)
	t.Cleanup(SetHasNetwork(func() bool { return false }))

	if !OfflineFailure(provider.Provider{ID: "a"}, http.StatusBadGateway, []byte("dial tcp 1.2.3.4:443: i/o timeout"), false) {
		t.Fatal("expected offline verdict when hasNetwork is false")
	}
	if OfflineFailure(provider.Provider{ID: "a"}, http.StatusBadGateway, []byte("dial tcp 1.2.3.4:443: i/o timeout"), true) {
		t.Fatal("proxyDown must not be read as offline")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	ResetNotices(true)
	t.Cleanup(func() { ResetNotices(true) })

	now := time.Now()
	RecordNotice(LimitNotice{Key: "p/u", Why: "rate_limit", Status: 429, At: now, Until: now.Add(time.Hour)}, now)
	if got, ok := LimitNoticeOf("p/u"); !ok || got.Status != 429 {
		t.Fatalf("LimitNoticeOf = %+v, %v", got, ok)
	}
	ClearNotice("p/u")
	if _, ok := LimitNoticeOf("p/u"); ok {
		t.Fatal("ClearNotice did not drop notice")
	}
}

func TestKeyAliasesSessionMetadataAndTierRecord(t *testing.T) {
	id := access.Identity{Aliases: map[string]string{"fast": "openai/gpt-5.5"}}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"fast","messages":[]}`))
	req.Header.Set("Content-Type", "application/json")
	aliased := AliasRequest(req, id)
	b, _ := io.ReadAll(aliased.Body)
	if !strings.Contains(string(b), `"openai/gpt-5.5"`) {
		t.Fatalf("AliasRequest body = %s", b)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/v1/models/fast", nil)
	if got := AliasRequest(reqGet, id).URL.Path; got != "/v1/models/openai/gpt-5.5" {
		t.Fatalf("AliasRequest GET path = %q", got)
	}

	meta := RequestSessionMetadata(http.Header{}, []byte(`{"client_metadata":{"thread_source":"thread_title","parent_thread_id":"p1"}}`))
	kind := RequestCallKind(http.Header{}, meta, func(http.Header) string { return "" })
	if !IsTitleKind(kind) || TitleParentSession(http.Header{}, meta, kind, "s2") != "p1" {
		t.Fatalf("meta=%+v kind=%q", meta, kind)
	}

	if got := BodyTier(provider.Anthropic, []byte(`{"speed":"fast"}`)); got != "fast" {
		t.Fatalf("BodyTier anthropic = %q", got)
	}
	if got := UpstreamTier([]byte(`{"response":{"service_tier":"priority"}}`)); got != "priority" {
		t.Fatalf("UpstreamTier = %q", got)
	}
	if got := ServedTierAt(provider.HostOf(provider.CodexBase), "default"); got != "" {
		t.Fatalf("ServedTierAt CodexBase default = %q, want empty", got)
	}
}
