package codex

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/codexcat"
	"github.com/lovephilo/mini-magpie/internal/gateway/routing"
	"github.com/lovephilo/mini-magpie/internal/gateway/transport"
	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// signInTokenHook overrides Codex's kept ChatGPT sign-in reader in tests.
var signInTokenHook hook.Slot[func() (string, string, error)]

// SignInToken returns Codex's kept ChatGPT sign-in token and account ID.
func SignInToken() (string, string, error) {
	if fn, ok := signInTokenHook.Get(); ok && fn != nil {
		return fn()
	}
	return provider.CodexSignInAsKept()
}

// SetSignInToken overrides SignInToken (for tests) and returns a restore function.
func SetSignInToken(fn func() (string, string, error)) func() {
	return signInTokenHook.Set(fn)
}

// OwnOffMagpie is the request a Codex on this computer sent to /v1 for one of
// its own models that magpie serves nothing for, rewritten onto the ChatGPT
// backend's route (codexPath) and signed with Codex's own ChatGPT sign-in.
func OwnOffMagpie(r *http.Request, body []byte, model, codexPath string, isCodex bool, kind string, keyOrAccountHeld bool) (to *http.Request, why string) {
	if model == "" || strings.Contains(model, "/") || !transport.Local(r) {
		return nil, ""
	}
	if SideSet(kind) {
		return nil, ""
	}
	if !isCodex {
		return nil, ""
	}
	if _, _, ok := provider.Resolve(model); ok {
		return nil, ""
	}
	if provider.IsGroupRef(model) {
		return nil, ""
	}
	if _, ok := provider.GroupFor(model); ok {
		return nil, ""
	}
	if _, ok := provider.AutoStandIn(model); ok {
		return nil, ""
	}
	if _, off := routing.IDOff(model); off {
		return nil, ""
	}
	if _, off := provider.SwitchedOff(model); off {
		return nil, ""
	}
	if keyOrAccountHeld {
		return nil, ""
	}
	if !OwnModel(model) {
		return nil, ""
	}
	tok, acct, err := SignInToken()
	if err != nil || tok == "" {
		if err == nil {
			err = errors.New("Codex is signed out")
		}
		return nil, fmt.Sprintf("%q is one of Codex's own models, and this Codex thread was started while magpie was Codex's model provider, so it is still sent to magpie whatever Codex is set to now. "+
			"No ChatGPT account in magpie serves it, and magpie can't send it on Codex's own ChatGPT sign-in: %v. "+
			"Start a new thread in Codex for its own models, or add Codex's ChatGPT account in magpie (Providers)", model, err)
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = codexPath + "/responses"
	r2.URL.RawPath = ""
	r2.RequestURI = ""
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	r2.Header.Del("Content-Encoding")
	r2.Header.Del("Content-Length")
	// magpie's key and the header that names magpie Codex's provider are
	// magpie's own, never sent on to OpenAI
	r2.Header.Del("X-Api-Key")
	r2.Header.Del("X-Openai-Actor-Authorization")
	r2.Header.Set("Authorization", "Bearer "+tok)
	if acct != "" {
		r2.Header.Set("Chatgpt-Account-Id", acct)
	}
	return r2, ""
}

// OwnModel reports whether model is one of Codex's own, as the ChatGPT
// backend last listed it to Codex (models_cache.json, magpie's entries left
// out) or as the catalog has it for OpenAI.
func OwnModel(model string) bool {
	if _, ok := codexcat.CacheEntries()[model]; ok {
		return true
	}
	for _, m := range catalog.Provider("openai") {
		if m.ID == model {
			return true
		}
	}
	return false
}

// SideSet reports whether a side call of this kind has a setting naming where
// it goes (a model, or "off"). A thread's summary has none.
func SideSet(kind string) bool {
	st := settings.Load()
	switch {
	case routing.IsTitleKind(kind):
		return st.CodexTitles != ""
	case routing.IsDescriptionKind(kind):
		return st.CodexDescriptions != ""
	case routing.IsPredictionKind(kind):
		return st.CodexPredictions != ""
	case usage.PurposeOf(kind) == "kind:ambient_suggestions":
		return st.CodexSuggestions != ""
	}
	return false
}
