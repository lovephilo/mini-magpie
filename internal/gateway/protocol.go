package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/gateway/protocol"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/protocol preserving gateway's
// Format, whole-reply streaming, citation filtering, and Gemini schema helpers.
type (
	Format     = protocol.Format
	wholeEvent = protocol.WholeEvent
	obj        = map[string]json.RawMessage
)

const formatName = protocol.FormatName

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
