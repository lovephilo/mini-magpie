package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/gateway/tools"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/tools preserving gateway's
// browser tool schemas, web search scope & key-pool rotation, native search
// tallying, and MCP JSON-RPC exchange / gateway-key filtering helpers.
type (
	browserAction  = tools.BrowserAction
	searchScope    = tools.SearchScope
	searchArgs     = tools.SearchArgs
	keyRest        = tools.KeyRest
	searchTally    = tools.SearchTally
	mcpMessage     = tools.MCPMessage
	mcpExchange    = tools.MCPExchange
	mcpToolsFilter = tools.MCPToolsFilter
)

const (
	browserRecordTool   = tools.BrowserRecordTool
	browserShotWidth    = tools.BrowserShotWidth
	browserInstructions = tools.BrowserInstructions
	searchScopeSchema   = tools.SearchScopeSchema
	rateLimitRest       = tools.RateLimitRest
	rateLimitRestMin    = tools.RateLimitRestMin
	rateLimitRestMax    = tools.RateLimitRestMax
	turnedAwayRest      = tools.TurnedAwayRest
	outOfCreditRest     = tools.OutOfCreditRest
	hubServerName       = tools.HubServerName
)

var (
	browserActions     = tools.BrowserActions
	browserActionOrder = tools.BrowserActionOrder
	errCantAsk         = tools.ErrCantAsk
)

func browserOneTool() map[string]any { return tools.BrowserOneTool() }
func browserUnfold(raw json.RawMessage) (string, json.RawMessage, bool, error) {
	return tools.BrowserUnfold(raw)
}
func browserSay(s string) string              { return tools.BrowserSay(s) }
func browserSays(result map[string]any)       { tools.BrowserSays(result) }
func browserSmall(data string) (string, bool) { return tools.BrowserSmall(data) }
func browserTools() []any                     { return tools.BrowserTools() }
func browserToolNamed(name string) bool       { return tools.BrowserToolNamed(name) }

func searchCountArg(raw json.RawMessage) *int  { return tools.SearchCountArg(raw) }
func scopeOf(ctx context.Context) *searchScope { return tools.ScopeOf(ctx) }
func withScope(ctx context.Context, sc *searchScope) context.Context {
	return tools.WithScope(ctx, sc)
}
func siteOf(d string) string       { return tools.SiteOf(d) }
func sitesOf(in []string) []string { return tools.SitesOf(in) }
func searchScoped(ctx context.Context, query string) (context.Context, string) {
	return tools.SearchScoped(ctx, query)
}
func unscoped(ctx context.Context, query string) string { return tools.Unscoped(ctx, query) }

func searchKeyID(vendor, key string) string { return tools.SearchKeyID(vendor, key) }
func searchRestFor(vendor string, status int, retryAfter string, now time.Time) (time.Duration, string) {
	return tools.SearchRestFor(vendor, status, retryAfter, now)
}
func restSearchKey(vendor, key string, d time.Duration, why string, now time.Time) {
	tools.RestSearchKey(vendor, key, d, why, now)
}
func setSearchKeyRest(vendor, key string, r keyRest) { tools.SetSearchKeyRest(vendor, key, r) }
func wakeSearchKey(vendor, key string)               { tools.WakeSearchKey(vendor, key) }
func searchKeyRest(vendor, key string, now time.Time) (keyRest, bool) {
	return tools.SearchKeyRestAt(vendor, key, now)
}

// SearchKeyRest is why a search API's key rests now (searchKeyOrder asks
// it last), and until when; "" when it doesn't.
func SearchKeyRest(vendor, key string) (string, time.Time) {
	return tools.SearchKeyRest(vendor, key)
}
func searchKeyOrder(a provider.SearchAPI, keys []string, now time.Time) []int {
	return tools.SearchKeyOrder(a, keys, now)
}
func forgetSearchKeys()                     { tools.ForgetSearchKeys() }
func visitSearchKeyState(fn func(k, v any)) { tools.VisitSearchKeyState(fn) }
func keyLabel(i int, key string) string     { return tools.KeyLabel(i, key) }

func logNativeSearches(ctx context.Context, n int, at time.Time, agent, providerID, host, model string) {
	tools.LogNativeSearches(ctx, n, at, agent, providerID, host, model)
}

func readMCPBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	return tools.ReadMCPBody(w, r, limit)
}
func newMCPExchange(w http.ResponseWriter, canStream bool) *mcpExchange {
	return tools.NewMCPExchange(w, canStream)
}
func withMCPExchange(ctx context.Context, x *mcpExchange) context.Context {
	return tools.WithMCPExchange(ctx, x)
}
func mcpExchangeFrom(ctx context.Context) *mcpExchange { return tools.MCPExchangeFrom(ctx) }
func clientAnswered(m mcpMessage)                      { tools.ClientAnswered(m) }
func askClient(ctx context.Context, method string, params any, wait time.Duration) (mcpMessage, error) {
	return tools.AskClient(ctx, method, params, wait)
}

func keyMCPServerRefused(who access.Identity, server string) string {
	return tools.KeyMCPServerRefused(who, server)
}
func keyMCPToolRefused(who access.Identity, server, tool string) string {
	return tools.KeyMCPToolRefused(who, server, tool)
}
func mcpKeyServe(w http.ResponseWriter, r *http.Request, server string) bool {
	return tools.MCPKeyServe(w, r, server)
}
func mcpKeyCall(r *http.Request, server string, m mcpMessage) map[string]any {
	return tools.MCPKeyCall(r, server, m)
}
func mcpKeyList(r *http.Request, server string, result any) any {
	return tools.MCPKeyList(r, server, result)
}
func keepTools(b []byte, keep func(string) bool) ([]byte, bool) { return tools.KeepTools(b, keep) }
func mcpKeyGuard(w http.ResponseWriter, r *http.Request, server string) (http.ResponseWriter, *http.Request, func(), bool) {
	return tools.MCPKeyGuard(w, r, server)
}
func strictMCPBody(body []byte) ([]byte, []mcpMessage, error) { return tools.StrictMCPBody(body) }
