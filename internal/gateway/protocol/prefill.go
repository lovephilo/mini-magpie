package protocol

import (
	"encoding/json"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// A model that won't go on from a conversation ending with the
// assistant's message (#1447). OpenCode Go's Claude models refuse one,
// "This model does not support assistant message prefill. The
// conversation must end with a user message.", as Volcengine's Agent Plan
// does, "The last message cannot be from the assistant for a model that
// does not support prefill", and Gemini on Vertex AI's, "Requests ending
// with a model turn are not supported" (yycsyu; Gemini's own requests never
// end so: buildCodeAssistSent). The same providers' other models take it, so
// the refusal is remembered for that model on that provider and API, in
// unfit, and nowhere else.
//
// Such a conversation reaches the upstream two ways. magpie's own
// continuation of a reply cut mid-way (continuation.go) is not asked of
// that model again: the reply ends with the cut's own error, as it did
// before continuations, not with the refusal. A conversation the client
// sent ending with the assistant's message, which OpenAI's Chat and
// Responses APIs read as a turn already said, not one to go on from
// (Request.LastIsTurn), is asked with a user turn after it, as the
// refusal says: the conversation the model takes, answered after the
// assistant's message as an OpenAI upstream answers it. An Anthropic
// client's prefill is the client's own ask, and gets the refusal as
// Anthropic itself answers it.
// A request built in Gemini's own shape is the exception: every upstream
// of it turns the model's turn last away, so it never goes out so
// (buildCodeAssistSent, modelLastAsk).

// BadRequest reports whether status is one an upstream uses to refuse a
// request's contents.
func BadRequest(status int) bool {
	return status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
}

// PrefillRefusal is an upstream's refusal of a conversation ending with
// the assistant's message.
var PrefillRefusal = lazyre.New(`(?i)does not support (?:assistant message )?prefill|requests ending with a model turn are not supported`)

// PrefillRefused is how unfit remembers a provider's model refusing a
// conversation ending with the assistant's message.
func PrefillRefused(model string) string { return "prefill\x00" + model }

// RefusesPrefill says whether an upstream's answer refuses a prefill.
func RefusesPrefill(status int, body []byte) bool {
	return BadRequest(status) && PrefillRefusal.Match(body)
}

// CompactLastText is the user turn asked after a conversation ending with
// the assistant's message when the conversation is an agent compacting it
// with the ask in the system prompt (Compacting): "Continue." there reads
// as going on with the task, and the summary isn't written.
const CompactLastText = "Write the summary of the conversation above that the system prompt asks for."

// ModelLastAsk is the user turn put after a conversation ending with the
// model's turn, for an upstream that takes none (buildCodeAssistSent).
func ModelLastAsk(r *Request) string {
	if Compacting(r) {
		return CompactLastText
	}
	return ContinueText
}

// UserLastBody is a Chat or Responses request relayed as it is, with a
// user turn after its last message when that is the assistant's; false
// when it isn't.
func UserLastBody(chat bool, body []byte) ([]byte, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil {
		return body, false
	}
	field := "input"
	if chat {
		field = "messages"
	}
	var items []json.RawMessage
	if json.Unmarshal(m[field], &items) != nil || len(items) == 0 {
		return body, false
	}
	var last struct {
		Type      string            `json:"type"`
		Role      string            `json:"role"`
		ToolCalls []json.RawMessage `json:"tool_calls"`
	}
	json.Unmarshal(items[len(items)-1], &last)
	if last.Role != "assistant" || last.Type != "" && last.Type != "message" || len(last.ToolCalls) > 0 {
		return body, false
	}
	var turn any = map[string]any{"type": "message", "role": "user", "content": []map[string]string{{"type": "input_text", "text": ContinueText}}}
	if chat {
		turn = map[string]string{"role": "user", "content": ContinueText}
	}
	t, _ := json.Marshal(turn)
	m[field], _ = json.Marshal(append(items, t))
	out, err := json.Marshal(m)
	if err != nil {
		return body, false
	}
	return out, true
}
