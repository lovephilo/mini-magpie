package gateway

import (
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A model's own system prompt (liucl on X): the text the user gave one
// model in its Model settings (provider.ModelSystemPrompt) is added to
// every request for that model, whichever agent sends it, on every route
// that asks it (chat on each API, count_tokens), a signed-in account's and
// a plugin's included: it is added in the agent's own API before the
// request is translated or handed to a plugin's fetch.
//
// It is only ever added after what the agent says, never in its place and
// never before it, so an identity the agent's prompt starts with (Claude
// Code's) stays first and Codex's base_instructions are never changed:
//   - Anthropic: a text block after the last of system's blocks, or a
//     paragraph after a system that is one string; a request with none
//     gets it as its system.
//   - Chat: a paragraph at the end of the last of the system (or
//     developer) messages the conversation starts with; a conversation
//     starting with none gets a system message of its own first.
//   - Responses: instructions are never changed; a developer message of
//     its own goes after the system and developer items input starts
//     with (first when there are none), the same place every turn, so the
//     prefix before it stays cached. A turn that goes on from a stored
//     response (previous_response_id still set) is left as it is: its
//     input is only the new items, and the message would pile up in the
//     stored conversation.
//   - Gemini: a part after systemInstruction's, or a systemInstruction of
//     its own.
//
// Prepending is not offered. A model with no prompt of its own is sent the
// body byte for byte as the agent wrote it. magpie's own asks (titles, the
// router's classifier, search and vision stand-ins) go without it: their
// replies are magpie's to read, in a shape the text could break.
func withModelSystem(r *http.Request, p provider.Provider, model string, from provider.Protocol, body []byte) []byte {
	text := provider.ModelSystemPrompt(p.ID, model)
	if text == "" || magpiesOwnAsk(r) {
		return body
	}
	return addSystem(from, body, text)
}

// magpiesOwnAsk says r is a request magpie makes of a model for itself.
func magpiesOwnAsk(r *http.Request) bool {
	if r == nil {
		return false
	}
	ctx := r.Context()
	if on, set := ctx.Value(agentTurnKey{}).(bool); set && !on {
		return true // ownAsk: search and vision stand-ins
	}
	if ctx.Value(titleCheckKey{}) != nil {
		return true // a title, in the shape it is read in
	}
	return r.UserAgent() == RouterAgent // the router's classifier
}

// addSystem is body, in from's API, with text added after its system
// prompt (withModelSystem). A body it can't read, or with no place for
// it, is returned as it is; the edit is made in place in the bytes, the
// rest as the client wrote it.
func addSystem(from provider.Protocol, body []byte, text string) []byte {
	return protocol.AddSystem(from, body, text)
}
