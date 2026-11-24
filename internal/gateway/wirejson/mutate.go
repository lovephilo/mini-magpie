package wirejson

import (
	"bytes"
	"encoding/json"

	"github.com/tidwall/gjson"
)

// Carries reports whether a JSON value is present and not null.
func Carries(raw json.RawMessage) bool {
	s := bytes.TrimSpace(raw)
	return len(s) > 0 && string(s) != "null"
}

// WithFields sets top-level fields, keeping every other field as it was.
func WithFields(body []byte, fields map[string]any) []byte {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return body
	}
	for k, v := range fields {
		m[k] = v
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // <, > and & as the agent wrote them
	if enc.Encode(m) != nil {
		return body
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n"))
}

// WithoutFields drops top-level fields the vendor refuses to see: Qoder asks
// every model for Qwen's enable_thinking, which OpenAI turns away as an
// unrecognized argument.
func WithoutFields(body []byte, fields ...string) []byte {
	found := false
	for _, f := range fields {
		found = found || BodyHas(body, `"`+f+`"`)
	}
	if !found {
		return body
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return body
	}
	for _, f := range fields {
		delete(m, f)
	}
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// WithMembers returns body, a valid JSON object, with the top-level members
// named in set replaced by set's raw JSON values, keeping every other byte as
// it was (a name the body has twice is replaced at both).
func WithMembers(body []byte, set map[string][]byte) []byte {
	raw := TrimJSON(body)
	out := make([]byte, 0, len(raw)+len(set["tools"])+len(set["input"]))
	last := 0
	EachMemberAt(raw, func(k0, k1, v0, v1 int) bool {
		name, ok := UnquoteJSON(raw[k0:k1])
		if v, has := set[name]; ok && has {
			out = append(append(out, raw[last:v0]...), v...)
			last = v1
		}
		return true
	})
	return append(out, raw[last:]...)
}

// RewriteModel swaps the model field, keeping every other byte as it was:
// the fields in their order, and the text unescaped. A relay that only lets
// Claude Code in (packy) takes a body with its fields sorted and its < and >
// escaped, as re-encoding leaves it, for one tampered with (#179).
func RewriteModel(body []byte, model string) []byte {
	v := gjson.GetBytes(body, "model")
	if v.Type == gjson.String && v.Str == model {
		return body
	}
	if v.Type != gjson.String || v.Index <= 0 || !gjson.ValidBytes(body) {
		return WithFields(body, map[string]any{"model": model})
	}
	name, _ := json.Marshal(model)
	out := make([]byte, 0, len(body)+len(name))
	out = append(out, body[:v.Index]...)
	out = append(out, name...)
	return append(out, body[v.Index+len(v.Raw):]...)
}
