package protocol

import (
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

// ThinkingNeededRefusal is an upstream turning away a Messages request
// whose thinking isn't "enabled": thinking left out, or turned off as
// magpie does for a vendor's model asked without it
// (thinkingOffUnlessAsked). A relay in front of such a model answered
// Claude Desktop's connection check ({"max_tokens":1,"messages":[…"."]},
// no thinking) with `thinking.type must be "enabled"` (cybercaius on
// Discord, v0.1.1862, his own 天翼云 provider). Read off the reply, not
// the provider: any upstream that says it is asked again thinking.
var ThinkingNeededRefusal = lazyre.New(`(?i)thinking[._ ]type\W+(?:must|should|has to) be\W+enabled\b`)

// ThinkingNeeded is how unfit remembers an upstream that takes model only
// with thinking enabled (ThinkingNeededRefusal).
func ThinkingNeeded(model string) string { return "thinking needed\x00" + model }

// NeededBudget is the thinking budget a request that asked for none is
// sent at, for a model that needs thinking: Anthropic's least, which the
// reply limit is raised past (WithThinkingEnabled).
const NeededBudget = 1024

// WithThinkingEnabled is a Messages body that asked for no thinking, or
// turned it off, sent thinking at the least budget instead, for a model
// that takes no other: max_tokens is raised past the budget by what was
// asked (a budget must be below it), and the sampling a thinking request
// is refused with (temperature, top_p, top_k) left out. false for a body
// that asks to think already, or isn't JSON.
func WithThinkingEnabled(body []byte) ([]byte, bool) {
	if !gjson.ValidBytes(body) {
		return nil, false
	}
	switch gjson.GetBytes(body, "thinking.type").String() {
	case "enabled", "adaptive":
		return nil, false
	}
	maxTokens := gjson.GetBytes(body, "max_tokens").Int()
	if maxTokens <= NeededBudget {
		maxTokens = NeededBudget + max(maxTokens, 1)
	}
	out := wirejson.WithoutFields(body, "temperature", "top_p", "top_k")
	out = wirejson.WithFields(out, map[string]any{
		"thinking":   map[string]any{"type": "enabled", "budget_tokens": NeededBudget},
		"max_tokens": maxTokens,
	})
	return out, true
}

// MarkThinkingNeeded remembers that p takes model only thinking, by the
// name magpie knows it and the vendor's (wire), which forwardOnce reads
// off the body: thinking enabled isn't made adaptive for it there, as
// "enabled" is the one type it said it takes.
func MarkThinkingNeeded(u UnfitTracker, p provider.Provider, to provider.Protocol, model, wire string) {
	u.MarkUnfit(p.ID, ThinkingNeeded(model), to)
	if wire != "" && wire != model {
		u.MarkUnfit(p.ID, ThinkingNeeded(wire), to)
	}
}
