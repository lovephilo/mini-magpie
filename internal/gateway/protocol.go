package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

// Package-internal bridge to internal/gateway/protocol preserving gateway's
// Format, whole-reply streaming, citation filtering, Gemini schema shaping,
// and protocol wire-shaper / SSE-tidier helpers.
type (
	Format            = protocol.Format
	wholeEvent        = protocol.WholeEvent
	obj               = map[string]json.RawMessage
	phaseTidy         = protocol.PhaseTidy
	idTidy            = protocol.IDTidy
	responsesEnumTidy = protocol.ResponsesEnumTidy
	customStream      = protocol.CustomStream
	sigFieldTidy      = protocol.SigFieldTidy
	reasoningTidy     = protocol.ReasoningTidy
	toolUseIDs        = protocol.ToolUseIDs

	Kind           = protocol.Kind
	Part           = protocol.Part
	Hit            = protocol.Hit
	Message        = protocol.Message
	Tool           = protocol.Tool
	Request        = protocol.Request
	nsTool         = protocol.NSTool
	EventKind      = protocol.EventKind
	Event          = protocol.Event
	Usage          = protocol.Usage
	Result         = protocol.Result
	collector      = protocol.Collector
	clientCache    = protocol.ClientCache
	cachePoint     = protocol.CachePoint
	aUsage         = protocol.AnthropicUsage
	aCacheCreation = protocol.AnthropicCacheCreation
	aOutputDetails = protocol.AnthropicOutputDetails
)

const (
	formatName          = protocol.FormatName
	anthropicIDMark     = protocol.AnthropicIDMark
	interruptedTool     = protocol.InterruptedTool
	skipSignature       = protocol.SkipSignature
	phaseCommentary     = protocol.PhaseCommentary
	phaseFinal          = protocol.PhaseFinal
	heldMost            = protocol.HeldMost
	sigKeep             = protocol.SigKeep
	historyToolsRefused = protocol.HistoryToolsRefused
	stubToolDescription = protocol.StubToolDescription

	Text          = protocol.Text
	Image         = protocol.Image
	File          = protocol.File
	ToolCall      = protocol.ToolCall
	ToolResult    = protocol.ToolResult
	Thinking      = protocol.Thinking
	Search        = protocol.Search
	sealAnthropic = protocol.SealAnthropic
	sealResponses = protocol.SealResponses

	KStart      = protocol.KStart
	KText       = protocol.KText
	KThink      = protocol.KThink
	KSig        = protocol.KSig
	KToolStart  = protocol.KToolStart
	KToolArgs   = protocol.KToolArgs
	KStop       = protocol.KStop
	KUsage      = protocol.KUsage
	KError      = protocol.KError
	KSearch     = protocol.KSearch
	KImage      = protocol.KImage
	KThinkStart = protocol.KThinkStart
	KSealed     = protocol.KSealed
	KTextSig    = protocol.KTextSig
	KAlive      = protocol.KAlive
)

var (
	safeIDChars            = protocol.SafeIDChars
	customToolRefusal      = protocol.CustomToolRefusal
	idlessReasoningRefusal = protocol.IDlessReasoningRefusal
	effortRank             = protocol.EffortRank
	billingHeader          = protocol.BillingHeader
)

func newID() string { return protocol.NewID() }

func openAIFormat(raw json.RawMessage) *Format             { return protocol.OpenAIFormat(raw) }
func formatRefused(model string) string                    { return protocol.FormatRefused(model) }
func refusesFormat(status int, body []byte) bool           { return protocol.RefusesFormat(status, body) }
func schemaRefused(model string) string                    { return protocol.SchemaRefused(model) }
func withLine(system, s string) string                     { return protocol.WithLine(system, s) }
func bodyFormat(proto provider.Protocol, b []byte) *Format { return protocol.BodyFormat(proto, b) }
func formatInBody(proto provider.Protocol, body []byte, object bool) ([]byte, bool) {
	return protocol.FormatInBody(proto, body, object)
}

func wholeAsStream(w http.ResponseWriter, proto provider.Protocol, b []byte) bool {
	return protocol.WholeAsStream(w, proto, b)
}
func wholeEvents(proto provider.Protocol, b []byte) []wholeEvent {
	return protocol.WholeEvents(proto, b)
}
func chatWholeEvents(b []byte) []wholeEvent         { return protocol.ChatWholeEvents(b) }
func responsesWholeEvents(b []byte) []wholeEvent    { return protocol.ResponsesWholeEvents(b) }
func anthropicWholeEvents(b []byte) []wholeEvent    { return protocol.AnthropicWholeEvents(b) }
func aName(r json.RawMessage) bool                  { return protocol.IsToolName(r) }
func annotationLacksOffsets(a json.RawMessage) bool { return protocol.AnnotationLacksOffsets(a) }

func geminiNamed(id string) bool            { return protocol.GeminiNamed(id) }
func geminiSchemaShapes(body []byte) []byte { return protocol.GeminiSchemaShapes(body) }
func geminiToolTypes(body []byte) []byte    { return protocol.GeminiToolTypes(body, geminiFreeObjects) }

func unphased(it map[string]any) bool          { return protocol.Unphased(it) }
func anyUnphased(output gjson.Result) bool     { return protocol.AnyUnphased(output) }
func phaseOutput(output []any, done bool) bool { return protocol.PhaseOutput(output, done) }
func responsesEnumAllowed(ev []byte) bool      { return protocol.ResponsesEnumAllowed(ev) }
func set(m map[string]any, k string, f func(string) string) bool {
	return protocol.SetArgString(m, k, f)
}
func callKeyOf(ev map[string]any) string    { return protocol.CallKeyOf(ev) }
func jsonText(v any) string                 { return protocol.JSONText(v) }
func customToolRefused(model string) string { return protocol.CustomToolRefused(model) }
func hasCustomTool(body []byte) bool        { return protocol.HasCustomTool(body) }
func unsignedThinking(raw json.RawMessage) (json.RawMessage, bool) {
	return protocol.UnsignedThinking(raw)
}
func geminiInline(mediaType, data string) map[string]any {
	return protocol.GeminiInline(mediaType, data)
}
func firstChunk(data string) string        { return protocol.FirstChunk(data) }
func sigDir() string                       { return protocol.SigDir() }
func sigKey(sig string) string             { return protocol.SigKey(sig) }
func keepSignature(sig string) string      { return protocol.KeepSignature(sig) }
func keptSignature(key string) string      { return protocol.KeptSignature(key) }
func noteSigner(sig, by string)            { protocol.NoteSigner(sig, by) }
func signerOf(sig string) string           { return protocol.SignerOf(sig) }
func foreignSignature(sig, by string) bool { return protocol.ForeignSignature(sig, by) }
func magpieMadeReasoningRaw(raw json.RawMessage, id string) json.RawMessage {
	return protocol.MagpieMadeReasoningRaw(raw, id)
}
func toolBlocksPaired(body []byte) []byte          { return protocol.ToolBlocksPaired(body) }
func pairedMessages(msgs []byte) ([]byte, bool)    { return protocol.PairedMessages(msgs) }
func callsLast(content []byte) ([]byte, bool)      { return protocol.CallsLast(content) }
func saltCallID(id, salt string) string            { return protocol.SaltCallID(id, salt) }
func unsaltCallID(id string) (string, bool)        { return protocol.UnsaltCallID(id) }
func clientToolUseIDs(body []byte) map[string]bool { return protocol.ClientToolUseIDs(body) }
func saltedCallIDsBack(body []byte) []byte         { return protocol.SaltedCallIDsBack(body) }
func idlessReasoningRefused(model string) string   { return protocol.IDlessReasoningRefused(model) }
func withoutIDlessReasoning(body []byte) []byte    { return protocol.WithoutIDlessReasoning(body) }

func attachmentText(p Part) string            { return protocol.AttachmentText(p) }
func joinSplitCalls(ms []Message) []Message   { return protocol.JoinSplitCalls(ms) }
func saidAnything(parts []Part) bool          { return protocol.SaidAnything(parts) }
func argsOf(p Part) json.RawMessage           { return protocol.ArgsOf(p) }
func argsString(p Part) string                { return protocol.ArgsString(p) }
func parseArgs(s string) json.RawMessage      { return protocol.ParseArgs(s) }
func text(parts []Part) string                { return protocol.JoinText(parts) }
func lastUserTexts(r *Request) []string       { return protocol.LastUserTexts(r) }
func stringOrText(raw json.RawMessage) string { return protocol.StringOrText(raw) }
func toolOutput(raw json.RawMessage) (string, []Part, []Part) {
	return protocol.ToolOutput(raw)
}
func effortOf(s string) string                      { return protocol.EffortOf(s) }
func ByStrength(efforts []string) []string          { return protocol.ByStrength(efforts) }
func fitEffort(want string, levels []string) string { return protocol.FitEffort(want, levels) }
func budgetOf(effort string) int                    { return protocol.BudgetOf(effort) }
func ThinkingBudget(effort string) int              { return protocol.ThinkingBudget(effort) }
func effortOfBudget(n int) string                   { return protocol.EffortOfBudget(n) }
func audioType(format string) string                { return protocol.AudioType(format) }
func imagePart(u string) Part                       { return protocol.ImagePart(u) }
func toolLoadedText(name string) string             { return protocol.ToolLoadedText(name) }

func cacheMark1h() map[string]string               { return protocol.CacheMark1h() }
func withoutBillingHeader(system string) string    { return protocol.WithoutBillingHeader(system) }
func withImages(m Message) bool                    { return protocol.WithImages(m) }
func claudeThinking(text, signature string) string { return protocol.ClaudeThinking(text, signature) }
func claudePart(block json.RawMessage, summary Part) Part {
	return protocol.ClaudePart(block, summary)
}
func withoutClaudeSeals(body []byte) []byte { return protocol.WithoutClaudeSeals(body) }
func refusesHistoryTools(b []byte, names []string, toolless bool) bool {
	return protocol.RefusesHistoryTools(b, names, toolless)
}
func withHistoryTools(proto provider.Protocol, body []byte) ([]byte, []string, bool) {
	return protocol.WithHistoryTools(proto, body)
}
func historyCallNames(r *Request) []string { return protocol.HistoryCallNames(r) }

// Local JSON object helpers retained for gateway_hooks.go and gateway helpers.
func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func str(m obj, k string) string {
	var s string
	json.Unmarshal(m[k], &s)
	return s
}
