package protocol

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Format is the shape a client asked the answer to come in (structured
// output), read from whichever API it spoke: Responses' text.format,
// Chat's response_format, Anthropic's output_config.format, Gemini's
// generationConfig.responseMimeType with its schema. Each API it is built
// for again asks for it in its own words; one that can't is told it in
// the system prompt.
type Format struct {
	// Type is "json_schema" (Schema holds the schema the answer fits) or
	// "json_object" (any JSON object).
	Type string
	// Name and Description are json_schema's, as OpenAI's APIs take them;
	// Name is "response" where the client's API has none.
	Name, Description string
	Schema            json.RawMessage
	// Strict is the client's strict, nil when it said none.
	Strict *bool
	// Told is a JSON object asked for in place of a schema the system
	// prompt already holds.
	Told bool
}

// FormatName is the name a schema goes under when the client's API names
// none (Anthropic's, Gemini's): OpenAI requires one.
const FormatName = "response"

func sentRaw(v json.RawMessage) json.RawMessage {
	if t := strings.TrimSpace(string(v)); t == "" || t == "null" {
		return nil
	}
	return v
}

// OpenAIFormat reads the format OpenAI's APIs ask for, in Responses'
// text.format ({type, name, schema, strict, description}) or Chat's
// response_format ({type, json_schema: {name, schema, strict,
// description}}). nil for {type: "text"}, the default, and for anything
// else.
func OpenAIFormat(raw json.RawMessage) *Format {
	var f struct {
		Type        string          `json:"type"`
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Schema      json.RawMessage `json:"schema"`
		Strict      *bool           `json:"strict"`
		JSONSchema  *struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Schema      json.RawMessage `json:"schema"`
			Strict      *bool           `json:"strict"`
		} `json:"json_schema"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	switch f.Type {
	case "json_object":
		return &Format{Type: "json_object"}
	case "json_schema":
		if js := f.JSONSchema; js != nil {
			f.Name, f.Description, f.Schema, f.Strict = js.Name, js.Description, js.Schema, js.Strict
		}
		if len(sentRaw(f.Schema)) == 0 {
			// a schema of no shape is any JSON object
			return &Format{Type: "json_object"}
		}
		if f.Name == "" {
			f.Name = FormatName
		}
		return &Format{Type: "json_schema", Name: f.Name, Description: f.Description, Schema: f.Schema, Strict: f.Strict}
	}
	return nil
}

// JSONSchema returns the JSON schema the answer has to fit, or nil when
// there is none (no format, or any JSON object).
func (f *Format) JSONSchema() json.RawMessage {
	if f == nil || f.Type != "json_schema" {
		return nil
	}
	return f.Schema
}

// Responses formats f as Responses' text.format field.
func (f *Format) Responses() map[string]any {
	if f.Type != "json_schema" {
		return map[string]any{"type": "json_object"}
	}
	out := map[string]any{"type": "json_schema", "name": f.Name, "schema": f.Schema}
	if f.Description != "" {
		out["description"] = f.Description
	}
	if f.Strict != nil {
		out["strict"] = *f.Strict
	}
	return out
}

// Chat formats f as Chat Completions' response_format field.
func (f *Format) Chat() map[string]any {
	if f.Type != "json_schema" {
		return map[string]any{"type": "json_object"}
	}
	js := map[string]any{"name": f.Name, "schema": f.Schema}
	if f.Description != "" {
		js["description"] = f.Description
	}
	if f.Strict != nil {
		js["strict"] = *f.Strict
	}
	return map[string]any{"type": "json_schema", "json_schema": js}
}

// Instruction renders f as a system-prompt instruction for upstreams that
// cannot take a structured-output field directly.
func (f *Format) Instruction() string {
	if s := f.JSONSchema(); len(s) > 0 {
		return "Respond with a single JSON value and nothing else, matching this JSON schema:\n" + string(s) + "."
	}
	return "Respond with a single JSON object and nothing else."
}

// FormatRefused is how unfit remembers a provider turning away the format
// field for a model.
func FormatRefused(model string) string { return "response_format:" + model }

// formatRefusal is an upstream's 400 naming the field structured output is
// asked for in, in any API's words.
var formatRefusal = lazyre.New(`(?i)response_format|json_schema|json_object|output_config\.format|text\.format|structured.output|response_?mime_?type|response_?json_?schema|response_?schema`)

// RefusesFormat reports whether an upstream's answer turned the request away
// over its format.
func RefusesFormat(status int, body []byte) bool {
	return (status == 400 || status == 422) && formatRefusal.Match(body)
}

// SchemaRefused is how unfit remembers a provider turning away a schema
// while it takes any JSON object.
func SchemaRefused(model string) string { return "json_schema:" + model }

// WithLine appends s to system separated by a blank line.
func WithLine(system, s string) string {
	if system != "" {
		system += "\n\n"
	}
	return system + s
}

// BodyFormat reads the structured output format requested by a raw request body.
func BodyFormat(proto provider.Protocol, body []byte) *Format {
	switch proto {
	case provider.Responses:
		return OpenAIFormat(json.RawMessage(gjson.GetBytes(body, "text.format").Raw))
	case provider.Chat:
		return OpenAIFormat(json.RawMessage(gjson.GetBytes(body, "response_format").Raw))
	case provider.Anthropic:
		if f := gjson.GetBytes(body, "output_config.format"); f.Get("type").String() == "json_schema" && f.Get("schema").IsObject() {
			return &Format{Type: "json_schema", Name: FormatName, Schema: json.RawMessage(f.Get("schema").Raw)}
		}
	}
	return nil
}

// FormatInBody rewrites a passed-through body so its structured-output format
// is moved into the system prompt (or downgraded from json_schema to json_object
// when object is true).
func FormatInBody(proto provider.Protocol, body []byte, object bool) ([]byte, bool) {
	f := BodyFormat(proto, body)
	if f == nil || object && (proto == provider.Anthropic || f.Type != "json_schema") {
		return body, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil {
		return body, false
	}
	line := f.Instruction()
	switch proto {
	case provider.Responses:
		text, _ := m["text"].(map[string]any)
		if text == nil {
			return body, false
		}
		if object {
			text["format"] = map[string]any{"type": "json_object"}
		} else if delete(text, "format"); len(text) == 0 {
			delete(m, "text")
		}
		s, _ := m["instructions"].(string)
		m["instructions"] = WithLine(s, line)
	case provider.Chat:
		if object {
			m["response_format"] = map[string]any{"type": "json_object"}
		} else {
			delete(m, "response_format")
		}
		m["messages"] = withSystemLine(m["messages"], line)
	case provider.Anthropic:
		oc, _ := m["output_config"].(map[string]any)
		if delete(oc, "format"); len(oc) == 0 {
			delete(m, "output_config")
		}
		switch s := m["system"].(type) {
		case []any:
			m["system"] = append(s, map[string]any{"type": "text", "text": line})
		case string:
			m["system"] = WithLine(s, line)
		default:
			m["system"] = line
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // <, > and & as the agent wrote them
	if enc.Encode(m) != nil {
		return body, false
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), true
}

// withSystemLine is a chat's messages with s said at the end of its first
// system (or developer) message, or in one of its own ahead of the rest
// when it has none.
func withSystemLine(v any, s string) []any {
	msgs, _ := v.([]any)
	for _, raw := range msgs {
		msg, ok := raw.(map[string]any)
		if !ok || msg["role"] != "system" && msg["role"] != "developer" {
			continue
		}
		switch c := msg["content"].(type) {
		case string:
			msg["content"] = WithLine(c, s)
			return msgs
		case []any:
			msg["content"] = append(c, map[string]any{"type": "text", "text": s})
			return msgs
		}
	}
	return append([]any{map[string]any{"role": "system", "content": s}}, msgs...)
}
