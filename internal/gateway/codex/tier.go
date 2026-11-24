package codex

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/gateway/routing"
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// TierField is the top-level JSON field name for OpenAI/Codex service tier.
const TierField = "service_tier"

// Tiered is the body of a request of Codex's with the service tier the user
// set for Codex (provider.CodexServiceTier) in place of the one Codex asked:
// none for the standard tier, "priority" (Codex's Fast) or "ultrafast" (its
// Ultra Fast). Unset, or another agent's request, goes as it came.
func Tiered(isCodex bool, body []byte, model string) []byte {
	set := provider.CodexServiceTier()
	if set == "" || !isCodex {
		return body
	}
	if set == "ultrafast" && !strings.Contains(model, "/") && !provider.UltraModels()[model] {
		set = "priority"
	}
	if set == settings.CodexTierStandard {
		set = ""
	}
	return WithServiceTier(body, set)
}

// KeyTiered is body with the service tier the gateway key behind r is set
// to (access.Key.ServiceTier) in place of the one the client asked, for any
// OpenAI-API request. "" follows the request.
func KeyTiered(r *http.Request, body []byte, model string) []byte {
	set := access.Caller(r.Context()).ServiceTier
	if set == "" {
		return body
	}
	if set == "ultrafast" && !strings.Contains(model, "/") && !provider.UltraModels()[model] {
		set = "priority"
	}
	if set == settings.CodexTierStandard {
		set = ""
	}
	return WithServiceTier(body, set)
}

// FastTier is body with a service_tier of "fast" rewritten to "priority",
// every other byte as it came.
func FastTier(body []byte) []byte {
	if t := routing.TopValue(body, TierField); t.Type != gjson.String || t.Str != "fast" {
		return body
	}
	return WithServiceTier(body, "priority")
}

// WithServiceTier is body with its top-level service_tier set to tier, or
// without one for "", every other byte as it came. A body that isn't a
// JSON object goes as it came.
func WithServiceTier(body []byte, tier string) []byte {
	cur, found, ok := wirejson.TopMember(body, TierField)
	if !ok || !found && tier == "" {
		return body
	}
	want := []byte(`"` + tier + `"`)
	if found && bytes.Equal(bytes.TrimSpace(cur), want) {
		return body
	}
	b := wirejson.WithoutTopMember(body, TierField)
	if tier == "" {
		return b
	}
	i := bytes.IndexByte(b, '{')
	if i < 0 {
		return body
	}
	sep := ","
	if j := wirejson.SkipJSONSpace(b, i+1); j < len(b) && b[j] == '}' {
		sep = ""
	}
	return protocol.InsertAt(b, i+1, `"`+TierField+`":`+string(want)+sep)
}
