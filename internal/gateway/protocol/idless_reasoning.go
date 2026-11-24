package protocol

import (
	"encoding/json"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// IDlessReasoningRefusal is an upstream's Responses API turning a request
// away over a reasoning input item it reads as neither a message nor a
// tool's result: a DeepSeek channel's 422 "Input tag 'reasoning' found
// using 'type' does not match any of the expected tags: 'message',
// 'tool_result'" (yyhhyyyyyy on X), pydantic's words for a tagged union
// whose tag it has no member for. It takes a reasoning item with an id
// (one it gave, which Codex sends back), and refuses one without: the
// " " a step leads with when it has none (noReasoningItem, reasonFirst),
// or a translated turn's reasoning text (buildResponses), neither of which
// has an id.
var IDlessReasoningRefusal = lazyre.New(`(?i)input tag \\?['"]?reasoning\\?['"]? found using \\?['"]?type\\?['"]? does not match any of the expected tags`)

// IDlessReasoningRefused is how unfit remembers a provider turning away,
// for model, a reasoning item without an id (WithoutIDlessReasoning).
func IDlessReasoningRefused(model string) string { return "idless reasoning\x00" + model }

// WithoutIDlessReasoning is a Responses body without its reasoning input
// items that carry no id, for an upstream that refused one
// (IDlessReasoningRefusal). A body with none comes back as it is.
func WithoutIDlessReasoning(body []byte) []byte {
	if !wirejson.BodyHas(body, `"reasoning"`) {
		return body
	}
	var q map[string]json.RawMessage
	if wirejson.DecodeView(body, &q) != nil {
		return body
	}
	items, isList := wirejson.InputList(q["input"])
	if !isList {
		return body
	}
	kept := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		var it struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if wirejson.DecodeView(raw, &it) == nil && it.Type == "reasoning" && it.ID == "" {
			continue
		}
		kept = append(kept, raw)
	}
	if len(kept) == len(items) {
		return body
	}
	q["input"], _ = wirejson.MarshalJSON(kept)
	nb, err := wirejson.MarshalJSON(q)
	if err != nil {
		return body
	}
	return nb
}
