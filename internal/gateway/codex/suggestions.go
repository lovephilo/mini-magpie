package codex

import (
	"context"
	"log"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// MovedSuggestions is the reason Codex's prompt suggestions went on the model
// set for them (provider.CodexSuggestionsModel) rather than the one they asked.
const MovedSuggestions = "codex-suggestions"

// SuggestionsTo is the model one of the Codex app's prompt-suggestion calls
// (thread_source ambient_suggestions, and ambient_suggestion_safety) goes on:
// the one set for them, "" to leave it on asked.
func SuggestionsTo(isCodex bool, kind, asked string, refused func(string) string) string {
	if !isCodex || usage.PurposeOf(kind) != "kind:ambient_suggestions" {
		return ""
	}
	to := provider.CodexSuggestionsModel()
	if to == "" || to == asked {
		return ""
	}
	if refused != nil {
		if why := refused(to); why != "" {
			log.Printf("gateway: Codex's prompt suggestions stay on %s, not %s: %s", asked, to, why)
			return ""
		}
	}
	return to
}

type suggestionsAskedKey struct{}

// WithSuggestionsAsked carries the model a prompt-suggestion call asked for,
// put on the model set for them on the ChatGPT backend's route, to serve, so
// the trace and the ledger keep what it asked.
func WithSuggestionsAsked(r *http.Request, asked string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), suggestionsAskedKey{}, asked))
}

// SuggestionsAskedOf returns the original requested model carried by WithSuggestionsAsked.
func SuggestionsAskedOf(r *http.Request) string {
	s, _ := r.Context().Value(suggestionsAskedKey{}).(string)
	return s
}
