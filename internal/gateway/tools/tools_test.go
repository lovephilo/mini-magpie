package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestBrowserUnfoldAndRewrite(t *testing.T) {
	tool, args, shot, err := BrowserUnfold(json.RawMessage(`{"action":"tab_new","url":"https://example.com","screenshot":true}`))
	if err != nil || tool != "browser_tabs" || !shot || !strings.Contains(string(args), `"action":"new"`) {
		t.Fatalf("unexpected unfold: tool=%q args=%s shot=%v err=%v", tool, args, shot, err)
	}
	if _, _, _, err := BrowserUnfold(json.RawMessage(`{"action":"invalid"}`)); err == nil {
		t.Fatal("expected error for unknown browser action")
	}
	if got := BrowserSay("Call browser_tabs with action new and browser_click."); strings.Contains(got, "browser_") {
		t.Fatalf("BrowserSay leaked raw extension tool names: %q", got)
	}
	if !BrowserToolNamed("browser_click") || BrowserToolNamed("browser_nope") {
		t.Fatal("unexpected BrowserToolNamed result")
	}
}

func TestSearchScopeAndKeyRotation(t *testing.T) {
	ForgetSearchKeys()
	t.Cleanup(ForgetSearchKeys)

	args := SearchArgs{
		AllowedDomains: []string{"https://www.Go.dev/doc", "bad domain"},
		BlockedDomains: []string{"spam.example"},
		RecencyDays:    json.RawMessage(`"7"`),
		ContextSize:    "medium",
	}
	sc := args.Scope()
	if sc == nil || len(sc.Allowed) != 1 || sc.Allowed[0] != "go.dev" || sc.RecencyDays != 7 || sc.Size != "medium" {
		t.Fatalf("unexpected scope: %+v", sc)
	}
	ctx, q := SearchScoped(WithScope(context.Background(), sc), "gopher")
	if q != "gopher (site:go.dev) -site:spam.example" || Unscoped(ctx, q) != "gopher" {
		t.Fatalf("scoped=%q unscoped=%q", q, Unscoped(ctx, q))
	}

	now := time.Now()
	d, why := SearchRestFor("tavily", 432, "", now)
	if d != OutOfCreditRest || why != "out of credit" {
		t.Fatalf("SearchRestFor(tavily, 432) = %v, %q", d, why)
	}
	RestSearchKey("tavily", "k1", time.Hour, "out of credit", now)
	api := provider.SearchAPI{Vendor: "tavily", Pick: provider.SearchPickOrder}
	order := SearchKeyOrder(api, []string{"k1", "k2"}, now)
	if len(order) != 2 || order[0] != 1 || order[1] != 0 {
		t.Fatalf("expected healthy key k2 before resting k1, got %v", order)
	}
}

func TestSearchTallyAndMCPHelpers(t *testing.T) {
	var tally SearchTally
	tally.See(provider.Anthropic, []byte(`{"content_block":{"type":"server_tool_use","id":"s1","name":"web_search"}}`))
	tally.See(provider.Anthropic, []byte(`{"message":{"usage":{"server_tool_use":{"web_search_requests":2}}}}`))
	if tally.Count() != 2 {
		t.Fatalf("SearchTally.Count() = %d, want 2", tally.Count())
	}

	kept, changed := KeepTools([]byte(`{"result":{"tools":[{"name":"a"},{"name":"b"}]}}`), func(name string) bool { return name == "b" })
	if !changed || strings.Contains(string(kept), `"a"`) || !strings.Contains(string(kept), `"b"`) {
		t.Fatalf("KeepTools = %s (changed=%v)", kept, changed)
	}

	if _, _, err := StrictMCPBody([]byte(`{"METHOD":"tools/call","params":{"name":"a"}}`)); err == nil {
		t.Fatal("StrictMCPBody must reject non-canonical envelope key casing")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("123456"))
	if _, ok := ReadMCPBody(rec, req, 4); ok || rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("ReadMCPBody should reject oversized body with 413, got code=%d ok=%v", rec.Code, ok)
	}
}
