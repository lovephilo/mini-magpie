package protocol

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// AskedBetas are the betas an agent asked in its anthropic-beta header,
// but for its own sign-in's: Claude Code signed in to claude.ai asks
// oauth-2025-04-20, which names a credential that never leaves magpie, so
// a provider gets the request as magpie's key sends it.
func AskedBetas(in http.Header) []string {
	var out []string
	for _, v := range in.Values("anthropic-beta") {
		for _, b := range strings.Split(v, ",") {
			if b = strings.TrimSpace(b); b != "" && !strings.HasPrefix(b, "oauth-") {
				out = append(out, b)
			}
		}
	}
	return out
}

// BetaKey is a beta a provider refused, as remembered in unfit.
func BetaKey(beta string) string { return "anthropic-beta\x00" + beta }

// Betas is the list asked (header values, each maybe comma-separated),
// without repeats or betas p has refused.
func Betas(u UnfitTracker, p provider.Provider, asked []string) []string {
	var out []string
	for _, v := range asked {
		for _, b := range strings.Split(v, ",") {
			b = strings.TrimSpace(b)
			if b == "" {
				continue
			}
			if !u.Fits(p.ID, BetaKey(b), provider.Anthropic) || slices.Contains(out, b) {
				continue
			}
			out = append(out, b)
		}
	}
	return out
}

// FitUserBetas fits the anthropic-beta a signed request carries when the
// provider has one of the user's own (header.anthropic-beta), which Sign
// added after the agent's: a beta of the user's is left out only once the
// provider has refused it, as the agent's are, and the retry goes without.
// The header keeps the name as the user wrote it.
func FitUserBetas(u UnfitTracker, p provider.Provider, h http.Header) {
	if !slices.ContainsFunc(slices.Collect(maps.Keys(p.Headers)), provider.ListHeader) {
		return
	}
	for k, vs := range h {
		if !provider.ListHeader(k) {
			continue
		}
		if bs := Betas(u, p, vs); len(bs) > 0 {
			h[k] = []string{strings.Join(bs, ",")}
		} else {
			delete(h, k)
		}
	}
}

// unexpectedBetas is the error of a provider that turns away betas it
// doesn't know: Unexpected value(s) `a`, `b` for the `anthropic-beta`
// header.
var unexpectedBetas = lazyre.New("(?i)unexpected values?(?:\\(s\\))?\\s+((?:`[^`]+`[,\\s]*(?:and\\s+)?)+)for the\\s+`anthropic-beta`")

var backquoted = lazyre.New("`([^`]+)`")

// unsupportedBetas is Copilot's word for the same: 400 "unsupported beta
// header(s): tool-search-tool-2025-10-19", the name Claude Code asks tool
// search by in Claude Desktop's Code tab once its toolSearchEnabled policy
// is on. Copilot answers the same request without it, defer_loading tools
// and all (and with advanced-tool-use-2025-11-20).
var unsupportedBetas = lazyre.New(`(?i)unsupported beta headers?(?:\(s\))?:\s*([a-z0-9][a-z0-9._-]*(?:\s*,\s*[a-z0-9][a-z0-9._-]*)*)`)

// RefuseBetas reads the betas an error from p names as unknown, remembers
// them so p isn't asked them again, and returns those it hadn't already.
func RefuseBetas(u UnfitTracker, p provider.Provider, errBody []byte) []string {
	var named []string
	if m := unexpectedBetas.FindSubmatch(errBody); m != nil {
		for _, q := range backquoted.FindAllSubmatch(m[1], -1) {
			named = append(named, string(q[1]))
		}
	} else if m := unsupportedBetas.FindSubmatch(errBody); m != nil {
		named = strings.Split(string(m[1]), ",")
	}
	var fresh []string
	for _, b := range named {
		b = strings.TrimSpace(b)
		if b != "" && u.Fits(p.ID, BetaKey(b), provider.Anthropic) {
			u.MarkUnfit(p.ID, BetaKey(b), provider.Anthropic)
			fresh = append(fresh, b)
		}
	}
	return fresh
}
