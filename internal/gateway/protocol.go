package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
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

	streamEncoder      = protocol.StreamEncoder
	fenceEncoder       = protocol.FenceEncoder
	freeObjectSpot     = protocol.FreeObjectSpot
	freeEncoder        = protocol.FreeEncoder
	freeTidy           = protocol.FreeTidy
	crDropper          = protocol.CRDropper
	crBytes            = protocol.CRBytes
	crEncoder          = protocol.CREncoder
	crTidy             = protocol.CRTidy
	writtenCall        = protocol.WrittenCall
	textCallSee        = protocol.TextCallSee
	textCallTidy       = protocol.TextCallTidy
	anthropicTextCalls = protocol.AnthropicTextCalls
	responsesTextCalls = protocol.ResponsesTextCalls
	geminiTextCalls    = protocol.GeminiTextCalls
	citer              = protocol.Citer

	anthropicDecoder  = protocol.AnthropicDecoder
	anthropicEncoder  = protocol.AnthropicEncoder
	aBlock            = protocol.AnthropicBlock
	aMessage          = protocol.AnthropicMessage
	chatDecoder       = protocol.ChatDecoder
	chatEncoder       = protocol.ChatEncoder
	chatTidy          = protocol.ChatTidy
	chatWhole         = protocol.ChatWhole
	cUsage            = protocol.ChatUsage
	codeAssistDecoder = protocol.CodeAssistDecoder
	geminiEncoder     = protocol.GeminiEncoder
	gThinking         = protocol.GeminiThinking
	nsTidy            = protocol.NSTidy
	responsesDecoder  = protocol.ResponsesDecoder
	responsesEncoder  = protocol.ResponsesEncoder
	rArgs             = protocol.ResponsesArgs
	rText             = protocol.ResponsesText
	rTool             = protocol.ResponsesTool
	rUsage            = protocol.ResponsesUsage
	searchTidy        = protocol.SearchTidy
	sigTidy           = protocol.SigTidy
	wireAt            = protocol.WireAt
	voidRooms         = protocol.VoidRooms
	refusedThinking   = protocol.RefusedThinking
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
	placeholderNote     = protocol.PlaceholderNote
	noteBlock           = protocol.NoteBlock
	KindCompact         = protocol.KindCompact
	continueText        = protocol.ContinueText
	compactLastText     = protocol.CompactLastText
	toolStrictRefused   = protocol.ToolStrictRefused
	liteHeader          = protocol.LiteHeader
	liteNamespace       = protocol.LiteNamespace
	citedTextMost       = protocol.CitedTextMost
	refusedStatus       = protocol.RefusedStatus
	emptyReply          = protocol.EmptyReply
	reloopedError       = protocol.ReloopedError
	highRiskRefusal     = protocol.HighRiskRefusal
	defaultMaxTokens    = protocol.DefaultMaxTokens
	classifierRoom      = protocol.ClassifierRoom
	outputReplay        = protocol.OutputReplay
	imageNamespace      = protocol.ImageNamespace
	imageToolRefused    = protocol.ImageToolRefused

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

	aiStudioHost        = protocol.AIStudioHost
	deepseekHost        = protocol.DeepseekHost
	noReasoning         = protocol.NoReasoning
	sigEnd              = protocol.SigEnd
	sigKept             = protocol.SigKept
	sigMark             = protocol.SigMark
	thinkingConfigField = protocol.ThinkingConfigField
)

var (
	safeIDChars              = protocol.SafeIDChars
	customToolRefusal        = protocol.CustomToolRefusal
	idlessReasoningRefusal   = protocol.IDlessReasoningRefusal
	effortRank               = protocol.EffortRank
	billingHeader            = protocol.BillingHeader
	anthropicModel           = protocol.AnthropicModel
	prefillRefusal           = protocol.PrefillRefusal
	toolStrictRefusal        = protocol.ToolStrictRefusal
	contentParts             = protocol.ContentParts
	contentPartsSpace        = protocol.ContentPartsSpace
	filterReasons            = protocol.FilterReasons
	tooLongRe                = protocol.TooLongRe
	paceWords                = protocol.PaceWords
	nativeSealedAgentPayload = protocol.NativeSealedAgentPayload
	openaiItemPrefix         = protocol.OpenAIItemPrefix
	mandatoryReasoning       = protocol.MandatoryReasoning
	effortLevelsNamed        = protocol.EffortLevelsNamed
	noneQuoted               = protocol.NoneQuoted
	otherOffNamed            = protocol.OtherOffNamed
	alwaysThinks             = protocol.AlwaysThinks
	asksBetweenTools         = protocol.AsksBetweenTools
	deepseekEfforts          = protocol.DeepseekEfforts
	effortInOutputConfig     = protocol.EffortInOutputConfig
	gemini3Levels            = protocol.Gemini3Levels
	messageReasoning         = protocol.MessageReasoning
	samplingDeprecated       = protocol.SamplingDeprecated
	signatureRefused         = protocol.SignatureRefused
	thoughtSignatureField    = protocol.ThoughtSignatureField
	unsafeToolID             = protocol.UnsafeToolID
)

func newID() string                   { return protocol.NewID() }
func anthropicOutID(id string) string { return protocol.AnthropicOutID(id) }
func anthropicInID(id string) string  { return protocol.AnthropicInID(id) }
func safeCallID(mark, id string) string {
	return protocol.SafeCallID(mark, id)
}
func rawCallID(mark, id string) string {
	return protocol.RawCallID(mark, id)
}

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
func geminiToolTypes(body []byte) []byte    { return protocol.GeminiToolTypes(body) }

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

func takesEffortUpdates(p provider.Provider, model string) bool {
	return protocol.TakesEffortUpdates(p, model)
}
func withEffortUpdates(conv, who, model, effort string, body []byte) ([]byte, bool) {
	return protocol.WithEffortUpdates(conv, who, model, effort, body)
}
func effortUpdatesRefused(who, model string) { protocol.EffortUpdatesRefused(who, model) }
func resetEffortThreads()                    { protocol.ResetEffortThreads() }
func effortUpdated(body []byte) string       { return protocol.EffortUpdated(body) }
func updateEffort(it []byte) string          { return protocol.UpdateEffort(it) }
func withEffortUpdated(body []byte, effort string) []byte {
	return protocol.WithEffortUpdated(body, effort)
}

func unfence(said string) (string, bool)           { return protocol.Unfence(said) }
func unfencedResult(res Result, r *Request) Result { return protocol.UnfencedResult(res, r) }

func notesPlaceholders(p provider.Provider, from provider.Protocol, body []byte) bool {
	return protocol.NotesPlaceholders(p, from, body)
}
func withPlaceholderNote(from provider.Protocol, body []byte) []byte {
	return protocol.WithPlaceholderNote(from, body)
}
func insertAt(body []byte, i int, s string) []byte { return protocol.InsertAt(body, i, s) }
func isSystemRole(m gjson.Result) bool             { return protocol.IsSystemRole(m) }

func freeObjectSpots(root gjson.Result) []freeObjectSpot  { return protocol.FreeObjectSpots(root) }
func geminiFreeObjects(body []byte) []byte                { return protocol.GeminiFreeObjects(body) }
func freeObjectPaths(tools []Tool) map[string][][]string  { return protocol.FreeObjectPaths(tools) }
func freeObjectPathsOf(body []byte) map[string][][]string { return protocol.FreeObjectPathsOf(body) }
func geminiServed(wires map[string]string, p provider.Provider, model string) bool {
	return protocol.GeminiServed(wires, p, model)
}
func freeArgs(args string, paths [][]string) string { return protocol.FreeArgs(args, paths) }
func freeResult(res Result, tools map[string][][]string) Result {
	return protocol.FreeResult(res, tools)
}

func glmFlash(id string) bool { return protocol.GLMFlash(id) }
func glmServed(wires map[string]string, p provider.Provider, model string) bool {
	return protocol.GLMServed(wires, p, model)
}
func dropCR(s string) string     { return protocol.DropCR(s) }
func dropRawCR(s string) string  { return protocol.DropRawCR(s) }
func crResult(res Result) Result { return protocol.CRResult(res) }

func textCallNames(tools []Tool) map[string]bool  { return protocol.TextCallNames(tools) }
func chatToolNames(body []byte) map[string]bool   { return protocol.ChatToolNames(body) }
func geminiToolNames(body []byte) map[string]bool { return protocol.GeminiToolNames(body) }
func textCallAt(s string) (int, int)              { return protocol.TextCallAt(s) }
func parseTextCalls(s string, names map[string]bool) ([]writtenCall, string, bool) {
	return protocol.ParseTextCalls(s, names)
}
func tagsOnly(s string) bool { return protocol.TagsOnly(s) }
func textCallID() string     { return protocol.TextCallID() }
func mayWriteCalls(b []byte, names map[string]bool) bool {
	return protocol.MayWriteCalls(b, names)
}
func wholeTextCalls(msg map[string]json.RawMessage, names map[string]bool) (bool, bool) {
	return protocol.WholeTextCalls(msg, names)
}

func badRequest(status int) bool                  { return protocol.BadRequest(status) }
func compacting(req *Request) bool                { return protocol.Compacting(req) }
func prefillRefused(model string) string          { return protocol.PrefillRefused(model) }
func refusesPrefill(status int, body []byte) bool { return protocol.RefusesPrefill(status, body) }
func modelLastAsk(r *Request) string              { return protocol.ModelLastAsk(r) }
func userLastBody(chat bool, body []byte) ([]byte, bool) {
	return protocol.UserLastBody(chat, body)
}
func withoutToolStrict(proto provider.Protocol, body []byte) ([]byte, bool) {
	return protocol.WithoutToolStrict(proto, body)
}
func inputKindsRefused(model string) string { return protocol.InputKindsRefused(model) }
func hasOtherItem(body []byte) bool         { return protocol.HasOtherItem(body) }
func keepsBillingLine(to provider.Protocol, model, wire string) bool {
	return protocol.KeepsBillingLine(to, model, wire)
}
func dropsBillingLine(p provider.Provider, to provider.Protocol, model, wire string) bool {
	return protocol.DropsBillingLine(p, to, model, wire)
}
func withoutBillingLine(body []byte) []byte  { return protocol.WithoutBillingLine(body) }
func shapeChatTools(body []byte) []byte      { return protocol.ShapeChatTools(body) }
func textPartsAsString(body []byte) []byte   { return protocol.TextPartsAsString(body) }
func emptyContent(c gjson.Result) bool       { return protocol.EmptyContent(c) }
func liftMessageTools(body []byte) []byte    { return protocol.LiftMessageTools(body) }
func fromLite(body []byte) []byte            { return protocol.FromLite(body) }
func withoutLiteMetadata(body []byte) []byte { return protocol.WithoutLiteMetadata(body) }
func withoutReasoningContext(body []byte) []byte {
	return protocol.WithoutReasoningContext(body)
}
func liteKept(p provider.Provider, to provider.Protocol, codex bool, model string) bool {
	return protocol.LiteKept(p, to, codex, model)
}
func codexModel(model string) bool           { return protocol.CodexModel(model) }
func liftAdditionalTools(body []byte) []byte { return protocol.LiftAdditionalTools(body) }
func toolsByName(tools []any) map[string]map[string]any {
	return protocol.ToolsByName(tools)
}
func addTool(tools []any, have map[string]map[string]any, tm map[string]any) []any {
	return protocol.AddTool(tools, have, tm)
}
func citesOf(line string, hits []Hit) []map[string]any { return protocol.CitesOf(line, hits) }
func firstRunes(s string, n int) string                { return protocol.FirstRunes(s, n) }

func upstreamOf(b []byte) string   { return protocol.UpstreamOf(b) }
func upstreamStop(b []byte) string { return protocol.UpstreamStop(b) }
func replyEnds(proto provider.Protocol, data, stop string) bool {
	return protocol.ReplyEnds(proto, data, stop)
}
func lastEvent(t string) bool                { return protocol.LastEvent(t) }
func geminiEnds(data []byte) bool            { return protocol.GeminiEnds(data) }
func geminiKin(p provider.Protocol) bool     { return protocol.GeminiKin(p) }
func eventType(data string) string           { return protocol.EventType(data) }
func carriedError(data string) (Event, bool) { return protocol.CarriedError(data) }
func streamErrorText(data string, errs ...json.RawMessage) string {
	return protocol.StreamErrorText(data, errs...)
}

func refusedNote(reason string) string        { return protocol.RefusedNote(reason) }
func errorCode(raw json.RawMessage) string    { return protocol.ErrorCode(raw) }
func policyRefusal(raw []byte) (string, bool) { return protocol.PolicyRefusal(raw) }
func filterRefused(data string) (string, int, json.RawMessage) {
	return protocol.FilterRefused(data)
}
func refusedCode(data string) string      { return protocol.RefusedCode(data) }
func tooLong(status int, msg string) bool { return protocol.TooLong(status, msg) }
func magpieSaid(msg string) bool          { return protocol.MagpieSaid(msg) }
func textStatus(msg string) int           { return protocol.TextStatus(msg) }
func namedStatusOf(errRaw []byte) int     { return protocol.NamedStatusOf(errRaw) }
func namedStatus(body []byte) int         { return protocol.NamedStatus(body) }

func pingEvery() time.Duration            { return protocol.PingEvery() }
func setPingEvery(d time.Duration) func() { return protocol.SetPingEvery(d) }
func offEffort(e string) bool             { return protocol.OffEffort(e) }
func onEffort(p provider.Provider, model string) string {
	return protocol.OnEffort(p, model)
}
func chatPrefill(host, model string) string     { return protocol.ChatPrefill(host, model) }
func searchModel(model string) bool             { return protocol.SearchModel(model) }
func searchTool(tools []Tool) Tool              { return protocol.SearchTool(tools) }
func toolRefs(content json.RawMessage) []string { return protocol.ToolRefs(content) }
func outputConfigEffort(body []byte) string     { return protocol.OutputConfigEffort(body) }
func bodyEffort(proto provider.Protocol, body []byte) string {
	return protocol.BodyEffort(proto, body)
}
func requestEffort(proto provider.Protocol, body []byte) string {
	return protocol.RequestEffort(proto, body)
}

// Core codecs and codec-adjacent helpers moved to internal/gateway/protocol.
func accountAgent(p provider.Provider) string { return protocol.AccountAgent(p) }
func adaptiveOnly(model string) bool          { return protocol.AdaptiveOnly(model) }
func adaptiveThinking(body []byte) []byte     { return protocol.AsAdaptiveThinking(body) }
func AdaptiveThinking(model string) bool      { return protocol.AdaptiveThinking(model) }
func AdaptiveWithEffort(model string) bool    { return protocol.AdaptiveWithEffort(model) }
func AsksAdaptively(model string) bool        { return protocol.AsksAdaptively(model) }
func ThinksOnlyWhenAsked(model string) bool   { return protocol.ThinksOnlyWhenAsked(model) }
func afterThought(t string) string            { return protocol.AfterThought(t) }
func anthropicBody(r *Request, model, host string, replay bool) []byte {
	return protocol.AnthropicBody(r, model, host, replay)
}
func anthropicReplaysThinking(host, model string) bool {
	return protocol.AnthropicReplaysThinking(host, model)
}
func anyVideo(r *Request) bool                       { return protocol.AnyVideo(r) }
func buildAnthropic(r *Request, model string) []byte { return protocol.BuildAnthropic(r, model) }
func buildChat(r *Request, model, host string, rejectTemp bool) []byte {
	return protocol.BuildChat(r, model, host, rejectTemp)
}
func buildCodeAssistSent(r *Request, sent string) []byte {
	return protocol.BuildCodeAssistSent(r, sent)
}
func buildGemini(r *Request, model string) ([]byte, error) { return protocol.BuildGemini(r, model) }
func buildHost(p provider.Provider) string                 { return protocol.BuildHost(p) }
func buildResponses(r *Request, model, host string, rejectTemp bool) []byte {
	return protocol.BuildResponses(r, model, host, rejectTemp)
}
func cacheKeyCamel(body []byte) []byte { return protocol.CacheKeyCamel(body) }
func callIDsSet(body []byte) bool      { return protocol.CallIDsSet(body) }
func callTo(item map[string]any, name string, named map[string]nsTool) map[string]any {
	return protocol.CallTo(item, name, named)
}
func chatCallIDs(body []byte) []byte { return protocol.ChatCallIDs(body) }
func chatCallSignatures(body []byte, gemini bool, by string, keep bool) []byte {
	return protocol.ChatCallSignatures(body, gemini, by, keep)
}
func chatReplaysReasoning(host, model string) bool {
	return protocol.ChatReplaysReasoning(host, model)
}
func claudeVersionOf(model string) (major, minor int, ok bool) {
	return protocol.ClaudeVersionOf(model)
}
func codeAssistBody(p provider.Provider, r *Request, model string, wires map[string]string) []byte {
	return protocol.CodeAssistBody(p, r, model, wires)
}
func customInput(args string) string { return protocol.CustomInput(args) }
func decodeAnthropic(data string, emit func(Event)) error {
	return protocol.DecodeAnthropic(data, emit)
}
func geminiBodyEffort(body []byte) string { return protocol.GeminiBodyEffort(body) }
func geminiBodySignatures(body []byte, by string, keep bool) []byte {
	return protocol.GeminiBodySignatures(body, by, keep)
}
func geminiBudgets(model string) (off, least, most int, ok bool) {
	return protocol.GeminiBudgets(model)
}
func geminiCamel(body []byte) []byte       { return protocol.GeminiCamel(body) }
func geminiCompat(host, model string) bool { return protocol.GeminiCompat(host, model) }
func geminiGeneration(model string) int    { return protocol.GeminiGeneration(model) }
func geminiLevelBody(p provider.Provider, proto provider.Protocol, model string, body []byte) []byte {
	return protocol.GeminiLevelBody(p, proto, model, body)
}
func geminiLevelFor(model, effort string) string   { return protocol.GeminiLevelFor(model, effort) }
func geminiModel(id, name string) map[string]any   { return protocol.GeminiModel(id, name) }
func geminiParts(parts []Part) []map[string]any    { return protocol.GeminiParts(parts) }
func geminiRefusedLevel(body []byte) string        { return protocol.GeminiRefusedLevel(body) }
func giveCallIDs(body []byte) []byte               { return protocol.GiveCallIDs(body) }
func googleSignature(extra json.RawMessage) string { return protocol.GoogleSignature(extra) }
func grounding(parts []Part) map[string]any        { return protocol.Grounding(parts) }
func hasCurrentVideo(from provider.Protocol, body []byte) bool {
	if !bodyHas(body, "video") {
		return false
	}
	req, err := parse(from, body)
	return err == nil && protocol.CurrentVideo(req)
}
func hasSampling(body []byte) bool               { return protocol.HasSampling(body) }
func imageBlock(p Part) aBlock                   { return protocol.ImageBlock(p) }
func joinToolRuns(body []byte) []byte            { return protocol.JoinToolRuns(body) }
func mayMendUsage(b []byte) bool                 { return protocol.MayMendUsage(b) }
func namespacedIn(body []byte) map[string]nsTool { return protocol.NamespacedIn(body) }
func noVideo(id, model string) bool              { return protocol.NoVideo(id, model) }
func noteGeminiSigners(b []byte, by string)      { protocol.NoteGeminiSigners(b, by) }
func objectSchema(schema json.RawMessage) json.RawMessage {
	return protocol.ObjectSchema(schema)
}
func openAIUsage(raw json.RawMessage) (json.RawMessage, bool) {
	return protocol.OpenAIUsage(raw)
}
func orphanedToolOutputs(body []byte) []byte         { return protocol.OrphanedToolOutputs(body) }
func outputEffortAt(host, model string) bool         { return protocol.OutputEffortAt(host, model) }
func ownSignatures(req *Request, by string) *Request { return protocol.OwnSignatures(req, by) }
func pairFunctionTurns(contents []map[string]any) []map[string]any {
	return protocol.PairFunctionTurns(contents)
}
func pairToolBlocks(msgs []aMessage) []aMessage { return protocol.PairToolBlocks(msgs) }
func pairToolItems(body []byte) []byte          { return protocol.PairToolItems(body) }
func pairToolMessages(msgs []map[string]any) []map[string]any {
	return protocol.PairToolMessages(msgs)
}
func parseAnthropic(body []byte) (*Request, error) { return protocol.ParseAnthropic(body) }
func parseAnthropicRequest(body []byte, clientMarks bool) (*Request, error) {
	return protocol.ParseAnthropicRequest(body, clientMarks)
}
func parseChat(body []byte) (*Request, error)      { return protocol.ParseChat(body) }
func parseGemini(body []byte) (*Request, error)    { return protocol.ParseGemini(body) }
func parseResponses(body []byte) (*Request, error) { return protocol.ParseResponses(body) }
func rawToolsPaired(body []byte) (paired, ok bool) { return protocol.RawToolsPaired(body) }
func readAnthropic(body []byte, clientMarks, facts bool) (*Request, error) {
	return protocol.ReadAnthropic(body, clientMarks, facts)
}
func readChat(body []byte, facts bool) (*Request, error) { return protocol.ReadChat(body, facts) }
func readResponsesFor(body []byte, facts, keepInstructions bool) (*Request, error) {
	return protocol.ReadResponsesFor(body, facts, keepInstructions)
}
func reasoningDetailsAsContent(body []byte) []byte { return protocol.ReasoningDetailsAsContent(body) }
func refusesThinkingConfig(status int, body []byte) bool {
	return protocol.RefusesThinkingConfig(status, body)
}
func refusesThinkingOff(b []byte) bool                { return protocol.RefusesThinkingOff(b) }
func renderAnthropic(res Result, model string) []byte { return protocol.RenderAnthropic(res, model) }
func renderChat(res Result, model string) []byte      { return protocol.RenderChat(res, model) }
func renderGemini(res Result, model string) []byte    { return protocol.RenderGemini(res, model) }
func renderResponses(res Result, model string, named map[string]nsTool) []byte {
	return protocol.RenderResponses(res, model, named)
}
func replaysReasoning(model, host string) bool    { return protocol.ReplaysReasoning(model, host) }
func responsesParts(raw json.RawMessage) []Part   { return protocol.ResponsesParts(raw) }
func samplingAsTaken(body []byte) []byte          { return protocol.SamplingAsTaken(body) }
func sealedArgs(args string) ([]any, bool)        { return protocol.SealedArgs(args) }
func sealsItsOwn(p provider.Provider) bool        { return protocol.SealsItsOwn(p) }
func searchAsFunction(body []byte) ([]byte, bool) { return protocol.SearchAsFunction(body) }
func signaturesReach(p provider.Provider, to provider.Protocol, model string) bool {
	return protocol.SignaturesReach(p, to, model)
}
func signedID(id, sig string) string { return protocol.SignedID(id, sig) }
func signersNoted(dec func(string, func(Event)) error, by string) func(string, func(Event)) error {
	return protocol.SignersNoted(dec, by)
}
func signsOwn(req *Request, by string) bool     { return protocol.SignsOwn(req, by) }
func silentAssistantsOut(body []byte) []byte    { return protocol.SilentAssistantsOut(body) }
func stopFromChat(s string) string              { return protocol.StopFromChat(s) }
func thinkingEffort(body []byte) []byte         { return protocol.ThinkingEffort(body) }
func thinkingOffAsTaken(body []byte) []byte     { return protocol.ThinkingOffAsTaken(body) }
func thinkingOffUnlessAsked(body []byte) []byte { return protocol.ThinkingOffUnlessAsked(body) }
func tidyLine(line []byte) []byte               { return protocol.TidyLine(line) }
func toolOfCall(name string) string             { return protocol.ToolOfCall(name) }
func toolPairsOut(body []byte) []byte           { return protocol.ToolPairsOut(body) }
func toolsPaired(msgs []map[string]any) bool    { return protocol.ToolsPaired(msgs) }
func turnEffort(body []byte) string             { return protocol.TurnEffort(body) }
func unportableVideo(to provider.Protocol, r *Request) string {
	return protocol.UnportableVideo(to, r)
}
func unsignCalls(r *Request)                      { protocol.UnsignCalls(r) }
func unsignedID(id string) (string, string)       { return protocol.UnsignedID(id) }
func videoInput(id, model string) *bool           { return protocol.VideoInput(id, model) }
func videoRefused(model, group string) string     { return protocol.VideoRefused(model, group) }
func withBetweenTools(body []byte) ([]byte, bool) { return protocol.WithBetweenTools(body) }
func withOutputEffort(body []byte, levels []string) []byte {
	return protocol.WithOutputEffort(body, levels)
}
func withReasoningOnToolTurns(body []byte) []byte { return protocol.WithReasoningOnToolTurns(body) }
func withReasoningText(body []byte) []byte        { return protocol.WithReasoningText(body) }
func withThinkingOnToolTurns(body []byte) []byte  { return protocol.WithThinkingOnToolTurns(body) }
func withoutMessageReasoning(body []byte, fields []string) []byte {
	return protocol.WithoutMessageReasoning(body, fields)
}
func withoutSampling(body []byte) ([]byte, bool)      { return protocol.WithoutSampling(body) }
func withoutSearchCalls(body []byte) []byte           { return protocol.WithoutSearchCalls(body) }
func withoutSignatures(req *Request) (*Request, bool) { return protocol.WithoutSignatures(req) }
func withoutThinkingOff(body []byte) ([]byte, bool)   { return protocol.WithoutThinkingOff(body) }

func quietTo(pid, model string) bool { return protocol.QuietTo(pid, model) }
func withoutReasoningAsk(proto provider.Protocol, body []byte) []byte {
	return protocol.WithoutReasoningAsk(proto, body)
}
func withoutAnyReasoning(proto provider.Protocol, body []byte) []byte {
	return protocol.WithoutAnyReasoning(proto, body)
}
func thinkingBackOn(p provider.Provider, model string, req *Request) *Request {
	return protocol.ThinkingBackOn(p, model, req)
}
func withWireAt(ctx context.Context, w *wireAt) context.Context { return protocol.WithWireAt(ctx, w) }
func wireAtFrom(ctx context.Context) *wireAt                    { return protocol.WireAtFrom(ctx) }
func noteWireEffort(ctx context.Context, to provider.Protocol, req *Request) {
	protocol.NoteWireEffort(ctx, to, req)
}
func wireEffort(to provider.Protocol, req *Request) (string, bool) {
	return protocol.WireEffort(to, req)
}
func noteWireModel(ctx context.Context, p provider.Provider, res *http.Response) {
	protocol.NoteWireModel(ctx, p, res)
}
func wireName(model, plugin, sentAs string) string { return protocol.WireName(model, plugin, sentAs) }
func mayDropImageTool(p provider.Provider) bool    { return protocol.MayDropImageTool(p) }
func withoutImageTool(body []byte) ([]byte, bool)  { return protocol.WithoutImageTool(body) }
func withoutImageToolReq(req *Request) (*Request, bool) {
	return protocol.WithoutImageToolReq(req)
}
func tokenFloor(msg []byte) int { return protocol.TokenFloor(msg) }
func withTokenFloor(body []byte, floor int) ([]byte, bool) {
	return protocol.WithTokenFloor(body, floor)
}

// serverUnfit adapts *Server's unfit tracker to protocol.UnfitTracker.
type serverUnfit struct{ s *Server }

func (u serverUnfit) Fits(providerID, key string, proto provider.Protocol) bool {
	return u.s.fits(providerID, key, proto)
}

func (u serverUnfit) MarkUnfit(providerID, key string, proto provider.Protocol) {
	u.s.markUnfit(providerID, key, proto)
}

// Anthropic adaptive shape refusals (protocol/anthropic_shapes.go).
const shapeRefs = protocol.ShapeRefs

func (s *Server) refuseShapes(p provider.Provider, errBody, body []byte) bool {
	return protocol.RefuseShapes(serverUnfit{s}, p, errBody, body)
}
func (s *Server) withoutRefusedShapes(p provider.Provider, body []byte) []byte {
	return protocol.WithoutRefusedShapes(serverUnfit{s}, p, body)
}
func withoutForeignDisplay(body []byte) []byte { return protocol.WithoutForeignDisplay(body) }
func withDisplay(body []byte, all bool) []byte { return protocol.WithDisplay(body, all) }
func hasDeferredTools(body []byte) bool        { return protocol.HasDeferredTools(body) }
func withoutDeferredTools(body []byte) []byte  { return protocol.WithoutDeferredTools(body) }
func withRefsSaid(body []byte) []byte          { return protocol.WithRefsSaid(body) }
func refsRefused(errBody []byte) bool          { return protocol.RefsRefused(errBody) }
func hasResultRefs(body []byte) bool           { return protocol.HasResultRefs(body) }
func withRefsAsText(body []byte) []byte        { return protocol.WithRefsAsText(body) }

// Anthropic beta header filtering (protocol/betas.go).
func askedBetas(in http.Header) []string { return protocol.AskedBetas(in) }
func betaKey(beta string) string         { return protocol.BetaKey(beta) }
func (s *Server) betas(p provider.Provider, asked []string) []string {
	return protocol.Betas(serverUnfit{s}, p, asked)
}
func (s *Server) fitUserBetas(p provider.Provider, h http.Header) {
	protocol.FitUserBetas(serverUnfit{s}, p, h)
}
func (s *Server) refuseBetas(p provider.Provider, errBody []byte) []string {
	return protocol.RefuseBetas(serverUnfit{s}, p, errBody)
}

// Output limits and void-room recovery (protocol/maxoutput.go).
const (
	leastReplyLeft    = protocol.LeastReplyLeft
	thinkingRoomBelow = protocol.ThinkingRoomBelow
	voidRoomUnknown   = protocol.VoidRoomUnknown
)

func outputLimit(p provider.Provider, model string) int { return protocol.OutputLimit(p, model) }
func userOutput(p provider.Provider, model string) int  { return protocol.UserOutput(p, model) }
func askedOutput(p provider.Provider, model string) int { return protocol.AskedOutput(p, model) }
func withMaxOutput(proto provider.Protocol, body []byte, limit int) []byte {
	return protocol.WithMaxOutput(proto, body, limit)
}
func replyLeft(msg []byte) int { return protocol.ReplyLeft(msg) }
func roomedOutput(n, window, promptTokens int) int {
	return protocol.RoomedOutput(n, window, promptTokens)
}
func contextOf(p provider.Provider, model string) int { return protocol.ContextOf(p, model) }
func withReplyCap(proto provider.Protocol, body []byte, limit int) ([]byte, bool) {
	return protocol.WithReplyCap(proto, body, limit)
}
func namesOutput(proto provider.Protocol, body []byte) bool { return protocol.NamesOutput(proto, body) }
func shortByDefault(p provider.Provider) bool               { return protocol.ShortByDefault(p) }
func withOwnOutput(p provider.Provider, model string, proto provider.Protocol, body []byte) []byte {
	return protocol.WithOwnOutput(p, model, proto, body)
}
func fillsOutput(p provider.Provider, to provider.Protocol) bool {
	return protocol.FillsOutput(p, to)
}
func outputFieldRefused(status int, body []byte) bool {
	return protocol.OutputFieldRefused(status, body)
}
func outputFillRefused(model string) string { return protocol.OutputFillRefused(model) }
func thinksByDefault(p provider.Provider, model string) bool {
	return protocol.ThinksByDefault(p, model)
}
func namesReasoning(proto provider.Protocol, body []byte) bool {
	return protocol.NamesReasoning(proto, body)
}
func withThinkingRoom(p provider.Provider, model string, proto provider.Protocol, body []byte) []byte {
	return protocol.WithThinkingRoom(p, model, proto, body)
}
func voidRoom(p provider.Provider, model string, spent int) int {
	return protocol.VoidRoom(p, model, spent)
}
func (s *Server) noteVoid(p provider.Provider, model string, spent int) bool {
	return s.voidRooms.Note(p, model, spent)
}
func (s *Server) voidRoomOf(providerID, model string) int {
	return s.voidRooms.Of(providerID, model)
}
func (s *Server) forgetVoidRoom(providerID, model string) {
	s.voidRooms.Forget(providerID, model)
}
func (s *Server) withVoidRoom(p provider.Provider, model string, proto provider.Protocol, body []byte) ([]byte, bool) {
	return s.voidRooms.Apply(p, model, proto, body)
}

// Root-union tool schema folding (protocol/object_root.go).
var rootUnionRefusal = protocol.RootUnionRefusal

func rootUnionRefused(model string) string { return protocol.RootUnionRefused(model) }
func (s *Server) foldsRoots(p provider.Provider, model string, proto provider.Protocol) bool {
	return protocol.FoldsRoots(serverUnfit{s}, p, model, proto)
}
func objectRootsBody(proto provider.Protocol, body []byte) ([]byte, bool) {
	return protocol.ObjectRootsBody(proto, body)
}
func objectRootsReq(req *Request) (*Request, bool) { return protocol.ObjectRootsReq(req) }

// Codex metadata passthrough refusal stripping (protocol/passthrough_refused.go).
const passthroughKey = protocol.PassthroughKey

func refusedPassthrough(msg []byte) (string, bool) { return protocol.RefusedPassthrough(msg) }
func passthroughRefused(field string) string       { return protocol.PassthroughRefused(field) }
func withoutPassthrough(body []byte, field string) ([]byte, bool) {
	return protocol.WithoutPassthrough(body, field)
}
func withoutPassthroughIf(body []byte, drop func(field string) bool) ([]byte, bool) {
	return protocol.WithoutPassthroughIf(body, drop)
}
func (s *Server) withoutRefusedPassthrough(providerID string, proto provider.Protocol, body []byte) []byte {
	return protocol.WithoutRefusedPassthrough(serverUnfit{s}, providerID, proto, body)
}

// Conversation language & cross-turn tool loop guard (protocol/reply_lang.go, protocol/tool_loop.go).
const (
	langEN          = protocol.LangEN
	langZH          = protocol.LangZH
	langZHTW        = protocol.LangZHTW
	langJA          = protocol.LangJA
	langKO          = protocol.LangKO
	langDE          = protocol.LangDE
	toolLoopRepeats = protocol.ToolLoopRepeats
	toolLoopWho     = protocol.ToolLoopWho
	tailItems       = protocol.TailItems
)

var (
	conversationKey = protocol.ConversationKey
	toolLoopNotices = protocol.ToolLoopNotices
)

type (
	toolLoop = protocol.ToolLoop
	exchange = protocol.Exchange
)

func conversationLang(from provider.Protocol, body []byte) string {
	return protocol.ConversationLang(from, body)
}
func langOf(s string) string                            { return protocol.LangOf(s) }
func mayLoop(from provider.Protocol, body []byte) bool  { return protocol.MayLoop(from, body) }
func tailOf(from provider.Protocol, body []byte) []byte { return protocol.TailOf(from, body) }
func toolLoopOf(msgs []Message) (toolLoop, bool)        { return protocol.ToolLoopOf(msgs) }
func exchangeOf(asked, said []Part) (exchange, bool)    { return protocol.ExchangeOf(asked, said) }

func (s *Server) stoppedToolLoop(w http.ResponseWriter, r *http.Request, from provider.Protocol, body []byte) bool {
	if settings.Shared().NoLoopGuard || !mayLoop(from, body) {
		return false
	}
	req, err := parse(from, tailOf(from, body))
	if err != nil {
		return false // serve says what is wrong with it
	}
	loop, ok := toolLoopOf(req.Messages)
	if !ok {
		return false
	}
	why := loop.Why()
	s.answeredHere(r, from, body, toolLoopWho, why, func() {
		writeLocalText(w, from, req, loop.Notice(conversationLang(from, body)))
	})
	return true
}

func writeLocalText(w http.ResponseWriter, from provider.Protocol, req *Request, text string) {
	events := make(chan Event, 4)
	events <- Event{Kind: KStart, MsgID: fmt.Sprintf("msg_magpie_%d", time.Now().UnixNano()), Model: req.Model}
	events <- Event{Kind: KText, Text: text}
	events <- Event{Kind: KStop, Stop: "stop"}
	close(events)
	relayStatus(w, from, "magpie", req, events, &Usage{}, func() {})
}

// Stream-only refusal, thinking-back, bound-thinking, thinking-needed, unknown-model.
func streamOnlyRefused(model string) string { return protocol.StreamOnlyRefused(model) }
func refusesWhole(proto provider.Protocol, body, reply []byte) bool {
	return protocol.RefusesWhole(proto, body, reply)
}

var (
	thinkingBackRefusal   = protocol.ThinkingBackRefusal
	boundRefusal          = protocol.BoundRefusal
	boundAt               = protocol.BoundAt
	thinkingNeededRefusal = protocol.ThinkingNeededRefusal
)

func reasoningBackRefused(body []byte) bool  { return protocol.ReasoningBackRefused(body) }
func thinkingBackNeeded(model string) string { return protocol.ThinkingBackNeeded(model) }
func (s *Server) withThinkingBack(p provider.Provider, to provider.Protocol, body []byte) []byte {
	return protocol.WithThinkingBack(serverUnfit{s}, p, to, body)
}
func fillThinkingBack(to provider.Protocol, body []byte) []byte {
	return protocol.FillThinkingBack(to, body)
}
func (s *Server) refuseThinkingBack(p provider.Provider, to provider.Protocol, body []byte, res *http.Response) bool {
	return protocol.RefuseThinkingBack(serverUnfit{s}, p, to, body, res)
}

func thinkingOwner(p provider.Provider) string { return protocol.ThinkingOwner(p) }
func thinkingKey(b gjson.Result) string        { return protocol.ThinkingKey(b) }
func withoutThinkingBlocks(body []byte, drop func(m, i int, b gjson.Result) bool) []byte {
	return protocol.WithoutThinkingBlocks(body, drop)
}
func (s *Server) withoutRefusedThinking(p provider.Provider, body []byte) []byte {
	return s.refusedThinking.WithoutRefused(p, body)
}
func (s *Server) refuseBoundThinking(p provider.Provider, errBody, body []byte) bool {
	return s.refusedThinking.RefuseBound(serverUnfit{s}, p, errBody, body)
}
func (s *Server) withoutForeignThinking(p provider.Provider, body []byte) []byte {
	return protocol.WithoutForeignThinkingIf(serverUnfit{s}, p, body)
}
func withoutForeignThinking(p provider.Provider, body []byte) []byte {
	return protocol.WithoutForeignThinking(p, body)
}

const neededBudget = protocol.NeededBudget

func thinkingNeeded(model string) string             { return protocol.ThinkingNeeded(model) }
func withThinkingEnabled(body []byte) ([]byte, bool) { return protocol.WithThinkingEnabled(body) }
func (s *Server) markThinkingNeeded(p provider.Provider, to provider.Protocol, model, wire string) {
	protocol.MarkThinkingNeeded(serverUnfit{s}, p, to, model, wire)
}

func unknownModel(asked, what string) string { return protocol.UnknownModel(asked, what) }

// Anthropic auto-mode safeguards and classifier fitting (protocol/automode.go).
func isServerReviewBeta(b string) bool { return protocol.IsServerReviewBeta(b) }
func (s *Server) serverReview(p provider.Provider, asked []string, body []byte) ([]string, []byte) {
	return protocol.ServerReview(serverUnfit{s}, p, asked, body)
}
func AutoModeReviewed(p provider.Provider, model string) bool {
	return protocol.AutoModeReviewed(p, model)
}
func AutoModeReviewable(p provider.Provider, model string) bool {
	return protocol.AutoModeReviewable(p, model)
}
func AutoModeAnswered(p provider.Provider, model string) bool {
	return protocol.AutoModeAnswered(p, model)
}
func autoModeClassifier(req *Request) bool { return protocol.AutoModeClassifier(req) }
func hasReply(msgs []Message) bool         { return protocol.HasReply(msgs) }
func fitAutoModeClassifier(p provider.Provider, model string, req *Request) {
	protocol.FitAutoModeClassifier(p, model, req)
}
func ownEffortField(model string) string { return protocol.OwnEffortField(model) }
func ownEffortRefused(status int, body []byte, sent string) (refused, value bool) {
	return protocol.OwnEffortRefused(status, body, sent, func(b []byte, s string) bool {
		_, named := effortRefused(b, s)
		return named
	})
}
func autoModeClassifierBody(model string, body []byte) []byte {
	return protocol.AutoModeClassifierBody(model, body)
}
func autoModeClassifierAsk(body []byte) bool { return protocol.AutoModeClassifierAsk(body) }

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
