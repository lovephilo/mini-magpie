package routing

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Disabled models (#1867, provider/disabled.go): a model the user turned
// off is refused on every route before anything is sent upstream, with a
// 403 in the API's own shape. A routing group goes on without it; one left
// with none is refused the same way. The catalog leaves a disabled model
// out, so the lists and the groups never offer it; the checks here are for
// the requests that name it anyway — an agent's old config, a session that
// was on it, a fallback, a sub-agent's pick, count_tokens, a decision
// model — and candidates() never plans one (perKeyBarred).

// DisabledError is what a request for a disabled model is told.
func DisabledError(id, pat string) string {
	return fmt.Sprintf("model %s is disabled in magpie (it matches %q in Settings › Models › Disabled models); enable it there or with `magpie model enable %s`. Only requests through magpie are refused", id, pat, pat)
}

// UnknownDisabledError is what every request is told while settings.json
// can't be read and no list of disabled models was read before it.
func UnknownDisabledError(id string) string {
	return fmt.Sprintf("model %s is disabled in magpie for now: settings.json can't be read, so magpie doesn't know which models are disabled; fix or restore settings.json", id)
}

// GroupDisabledError is what a request for a group whose every model is
// disabled is told.
func GroupDisabledError(id string, g provider.Group, off []string) string {
	return fmt.Sprintf("model %s is disabled in magpie: every model of the routing group %s is (%s); enable one in Settings › Models › Disabled models or with `magpie model enable`. Only requests through magpie are refused", id, g.Name, strings.Join(off, ", "))
}

// ModelOff is the refusal for p's model, resolved, as id names it to the
// caller; ok is false when it isn't disabled.
func ModelOff(p provider.Provider, model, id string) (string, bool) {
	if provider.DisabledUnknown() {
		return UnknownDisabledError(id), true
	}
	if pat, off := provider.ModelDisabled(p.ID, model); off {
		return DisabledError(id, pat), true
	}
	return "", false
}

// IDOff is the refusal for a model id as asked, resolved or not: a group's
// when every model it would have is disabled, else the model's.
func IDOff(id string) (string, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", false
	}
	if provider.DisabledUnknown() {
		return UnknownDisabledError(id), true
	}
	if len(provider.DisabledModels()) == 0 {
		return "", false
	}
	gid := id
	if g, ok := provider.GroupFor(id); ok {
		gid = g // a group asked by its bare id or name, as serve takes it
	}
	if g, off, ok := provider.GroupDisabledOut(gid); ok {
		return GroupDisabledError(id, g, off), true
	}
	if _, _, isGroup := provider.FindGroup(gid); isGroup {
		return "", false // a group with a model left: it goes on without the rest
	}
	if pat, off := provider.IDDisabled(id); off {
		return DisabledError(id, pat), true
	}
	if p, model, ok := provider.Resolve(id); ok {
		return ModelOff(p, model, id)
	}
	// a bare id that resolves to nothing because the catalog left it out:
	// one of the providers' models the user disabled ("embed-1" with
	// lib/embed-1 disabled), refused as itself, not as a model magpie
	// doesn't know
	if pat, off := provider.BareDisabled(id); off {
		return DisabledError(id, pat), true
	}
	return "", false
}

// RefuseOff answers a request for a disabled model with its 403 in proto's
// shape; false when the model isn't disabled.
func RefuseOff(w http.ResponseWriter, proto provider.Protocol, id string, writeErr func(http.ResponseWriter, provider.Protocol, int, string)) bool {
	msg, off := IDOff(id)
	if off {
		if writeErr != nil {
			writeErr(w, proto, http.StatusForbidden, msg)
		} else {
			http.Error(w, msg, http.StatusForbidden)
		}
	}
	return off
}

// CountOff is RefuseOff for count_tokens, id resolved as the count is: a
// bare group's name, an auto group's stand-in.
func CountOff(w http.ResponseWriter, proto provider.Protocol, id string, writeErr func(http.ResponseWriter, provider.Protocol, int, string)) bool {
	if gid, ok := provider.GroupFor(id); ok {
		id = gid
	}
	if sid, ok := provider.AutoStandIn(id); ok {
		id = sid
	}
	return RefuseOff(w, proto, id, writeErr)
}

// CodexNativeOff is the refusal for one of Codex's own models, asked at
// the ChatGPT backend's route by its bare id: disabled by that id, or as
// the codex provider's ("codex/gpt-5.5").
func CodexNativeOff(model string) (string, bool) {
	if model == "" {
		return "", false
	}
	if provider.DisabledUnknown() {
		return UnknownDisabledError(model), true
	}
	if pat, off := provider.IDDisabled(model); off {
		return DisabledError(model, pat), true
	}
	if pat, off := provider.ModelDisabled("codex", model); off {
		return DisabledError(model, pat), true
	}
	return "", false
}
