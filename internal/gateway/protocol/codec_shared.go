package protocol

import (
	"encoding/json"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

// DefaultMaxTokens is what a request naming no reply limit is sent on
// Anthropic's API for a model whose limit isn't known.
const DefaultMaxTokens = 16384

// ClassifierRoom is what a model that reasons is given on top of the
// classifier's own budget, as Claude Code gives a Claude model that can't
// turn its thinking off.
const ClassifierRoom = 2048

// OutputReplay is what Codex asks OpenAI for with output token replay on:
// each message's and call's own sealed copy.
const OutputReplay = "output.encrypted_content"

// NativeSealedAgentPayload matches native Fernet-style sealed agent payloads.
var NativeSealedAgentPayload = lazyre.New(`^gAAAAA[A-Za-z0-9_-]+={0,2}$`)

// OpenAIItemPrefix maps Responses call item types to the ID prefixes OpenAI
// requires on replay.
var OpenAIItemPrefix = map[string]string{
	"tool_search_call": "tsc_",
	"custom_tool_call": "ctc_",
}

// MandatoryReasoning matches OpenRouter's refusal of explicit reasoning-off
// requests for endpoints where reasoning cannot be disabled.
var MandatoryReasoning = lazyre.New(`(?i)reasoning is mandatory for this endpoint and cannot be disabled`)

// EffortLevelsNamed matches an error listing the reasoning levels a model takes.
var EffortLevelsNamed = lazyre.New(`(?i)\blow\b\W+(?:medium|high)\b`)

// NoneQuoted matches quoted reasoning effort "none" in vendor error messages.
var NoneQuoted = lazyre.New(`(?i)['"]none\\?['"]`)

// OtherOffNamed maps an off-effort value to the pattern matching the other
// off-effort value when a vendor lists supported levels.
var OtherOffNamed = map[string]*lazyre.RE{
	"none":    lazyre.New(`(?i)['"]minimal\\?['"]`),
	"minimal": NoneQuoted,
}

var pingEveryNS atomic.Int64

func init() {
	pingEveryNS.Store(int64(time.Minute))
}

// PingEvery returns the minimum interval between Anthropic SSE ping events
// sent to a client (comments are sent in between).
func PingEvery() time.Duration {
	return time.Duration(pingEveryNS.Load())
}

// SetPingEvery overrides PingEvery for tests and returns a restore function.
func SetPingEvery(d time.Duration) func() {
	prev := pingEveryNS.Swap(int64(d))
	return func() { pingEveryNS.Store(prev) }
}

// OffEffort reports whether e turns reasoning off (or to its lowest off-equivalent).
func OffEffort(e string) bool { return e == "none" || e == "minimal" }

// OnEffort returns the lowest non-off effort level supported by model on p,
// defaulting to "low" when none are known.
func OnEffort(p provider.Provider, model string) string {
	levels := slices.DeleteFunc(slices.Clone(p.Efforts(model)), OffEffort)
	return FitEffort("low", levels)
}

// ChatPrefill returns the prefill mode of a Chat upstream at host serving
// model ("prefix" for DeepSeek, "partial" for Kimi/Moonshot, "" elsewhere).
func ChatPrefill(host, model string) string {
	h := strings.ToLower(host)
	switch {
	case h == "api.deepseek.com" || strings.HasSuffix(h, ".deepseek.com"):
		return "prefix"
	case strings.Contains(h, "moonshot") || strings.Contains(h, "kimi"):
		return "partial"
	}
	if s, _, err := net.SplitHostPort(h); err == nil {
		h = s
	}
	h = strings.Trim(h, "[]")
	if h != "localhost" && !strings.HasSuffix(h, ".local") {
		if ip := net.ParseIP(h); ip == nil || !ip.IsLoopback() && !ip.IsPrivate() {
			return ""
		}
	}
	switch m := strings.ToLower(model); {
	case strings.Contains(m, "deepseek"):
		return "prefix"
	case strings.Contains(m, "kimi"):
		return "partial"
	}
	return ""
}

// SearchModel reports whether Code Assist runs googleSearch for model.
func SearchModel(model string) bool {
	l := strings.ToLower(model)
	return strings.Contains(l, "gemini") && !catalog.DrawsID(l)
}

// SearchTool constructs the web_search tool definition using a name not
// already taken by tools.
func SearchTool(tools []Tool) Tool {
	name := "web_search"
	for slices.ContainsFunc(tools, func(t Tool) bool { return t.Name == name }) {
		name = "magpie_" + name
	}
	return Tool{
		Name:        name,
		Description: "Search the web for current information: news, releases, documentation, prices, anything after your training or that you are unsure of. Returns what the pages found say, with their URLs. Cite the URLs you use.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"What to search for"}},"required":["query"]}`),
	}
}

// ToolRefs returns the tool names referenced by tool_reference blocks in a
// tool_result's content, in order.
func ToolRefs(content json.RawMessage) []string {
	if !wirejson.BodyHas(content, `"tool_reference"`) {
		return nil
	}
	var names []string
	gjson.ParseBytes(content).ForEach(func(_, b gjson.Result) bool {
		if n := b.Get("tool_name").String(); b.Get("type").String() == "tool_reference" && n != "" {
			names = append(names, n)
		}
		return true
	})
	return names
}

// OutputConfigEffort returns the effort named in an Anthropic request's
// top-level output_config or the last per-message output_config, or "".
func OutputConfigEffort(body []byte) string {
	var v struct {
		OutputConfig struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
		Messages []struct {
			OutputConfig *struct {
				Effort string `json:"effort"`
			} `json:"output_config"`
		} `json:"messages"`
	}
	if wirejson.Decode(body, &v) != nil {
		return ""
	}
	if e := EffortOf(v.OutputConfig.Effort); e != "" {
		return e
	}
	for i := len(v.Messages) - 1; i >= 0; i-- {
		if oc := v.Messages[i].OutputConfig; oc != nil {
			if e := EffortOf(oc.Effort); e != "" {
				return e
			}
		}
	}
	return ""
}

// BodyEffort is the reasoning effort a Chat or Responses request asks for,
// or an Anthropic one in its output_config, or a Gemini one in its
// generationConfig's thinkingConfig. A Responses request that changed it
// mid-thread asks for its last configuration_update's (EffortUpdated).
func BodyEffort(proto provider.Protocol, body []byte) string {
	var v struct {
		ReasoningEffort string `json:"reasoning_effort"`
		Reasoning       *struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
		OutputConfig *struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
	}
	if wirejson.Decode(body, &v) != nil {
		return ""
	}
	switch {
	case proto == provider.Chat:
		return v.ReasoningEffort
	case proto == provider.Responses && v.Reasoning != nil:
		if e := EffortUpdated(body); e != "" {
			return e
		}
		return v.Reasoning.Effort
	case proto == provider.Anthropic && v.OutputConfig != nil:
		return v.OutputConfig.Effort
	case proto == provider.Gemini:
		return GeminiBodyEffort(body)
	}
	return ""
}

// RequestEffort is the reasoning a request asks its model for, in its own
// API's words: reasoning_effort, reasoning.effort, or — for Anthropic, when
// it asks to think — output_config's effort or thinking's budget as the
// level it is nearest. "" when it asks for none.
func RequestEffort(proto provider.Protocol, body []byte) string {
	if proto != provider.Anthropic {
		return BodyEffort(proto, body)
	}
	var v struct {
		Thinking *struct {
			Type   string `json:"type"`
			Budget int    `json:"budget_tokens"`
		} `json:"thinking"`
		OutputConfig struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
	}
	if wirejson.Decode(body, &v) != nil || v.Thinking == nil || v.Thinking.Type != "enabled" && v.Thinking.Type != "adaptive" {
		return ""
	}
	if e := EffortOf(v.OutputConfig.Effort); e != "" {
		return e
	}
	if e := TurnEffort(body); e != "" {
		return e
	}
	return EffortOfBudget(v.Thinking.Budget)
}
