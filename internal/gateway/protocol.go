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
)

const (
	formatName      = protocol.FormatName
	anthropicIDMark = protocol.AnthropicIDMark
	interruptedTool = protocol.InterruptedTool
	skipSignature   = protocol.SkipSignature
	phaseCommentary = protocol.PhaseCommentary
	phaseFinal      = protocol.PhaseFinal
	heldMost        = protocol.HeldMost
	sigKeep         = protocol.SigKeep
)

var (
	safeIDChars            = protocol.SafeIDChars
	customToolRefusal      = protocol.CustomToolRefusal
	idlessReasoningRefusal = protocol.IDlessReasoningRefusal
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

// inSystem returns r with its structured-output format moved into the system
// prompt instead of asked for in a wire field, or r itself when it has none.
func (r *Request) inSystem() *Request {
	if r.Format == nil {
		return r
	}
	q := *r
	q.Format, q.FormatTold = nil, true
	if !r.Format.Told {
		q.System = withLine(q.System, r.Format.Instruction())
	}
	return &q
}

// asObject returns r downgraded from json_schema to json_object with the
// schema placed in the system prompt, or r itself when it asks for no schema.
func (r *Request) asObject() *Request {
	if r.Format == nil || r.Format.Type != "json_schema" {
		return r
	}
	q := *r
	q.Format = &Format{Type: "json_object", Told: true}
	q.System = withLine(q.System, r.Format.Instruction())
	return &q
}

// wantsJSON reports whether the client asked for structured output, either in
// a wire field or moved into the system prompt.
func (r *Request) wantsJSON() bool { return r.Format != nil || r.FormatTold }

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
