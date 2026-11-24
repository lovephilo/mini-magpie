package protocol

import (
	"bytes"
	"encoding/json"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Anthropic Messages and some compatible APIs require an object at the
// root of a tool schema. Messages requests are folded up front. Other
// APIs are retried after a refusal and the requirement is remembered.

// RootUnionRefusal is an upstream refusing a tool's parameters for a
// union at their root.
var RootUnionRefusal = lazyre.New(`(?i)tool parameter root must be an object type|does not support oneOf, allOf, or anyOf at the top level|schema must have type .object. and not have .oneOf.|schema must be a JSON Schema of .type: \\?"object\\?".`)

// RootUnionRefused is how unfit remembers model refusing one.
func RootUnionRefused(model string) string { return "root union\x00" + model }

// FoldsRoots reports whether p's requests for model go with their tools'
// parameters folded to an object root.
func FoldsRoots(u UnfitTracker, p provider.Provider, model string, proto provider.Protocol) bool {
	return proto == provider.Anthropic || !u.Fits(p.ID, RootUnionRefused(model), proto)
}

// ObjectRootsBody is a Chat, Responses or Messages body whose function
// tools' parameters (a Messages tool's input_schema) have an object root,
// and whether any was changed.
func ObjectRootsBody(proto provider.Protocol, body []byte) ([]byte, bool) {
	if (proto != provider.Chat && proto != provider.Responses && proto != provider.Anthropic) || !wirejson.BodyHas(body, `Of"`) {
		return body, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return body, false
	}
	tools, _ := m["tools"].([]any)
	if !foldTools(proto, tools) {
		return body, false
	}
	out, err := wirejson.MarshalPlain(m)
	if err != nil {
		return body, false
	}
	return out, true
}

// foldTools folds the parameters of the function tools among tools, a
// namespace's included, and reports whether it changed any.
func foldTools(proto provider.Protocol, tools []any) bool {
	changed := false
	for _, t := range tools {
		tm, _ := t.(map[string]any)
		if tm == nil {
			continue
		}
		if proto == provider.Responses && tm["type"] == "namespace" {
			nested, _ := tm["tools"].([]any)
			if foldTools(proto, nested) {
				changed = true
			}
			continue
		}
		if proto == provider.Anthropic {
			// a client tool; a server tool (web_search_…) has a type and
			// no input_schema
			if ps, _ := tm["input_schema"].(map[string]any); ps != nil && provider.ObjectRoot(ps) {
				changed = true
			}
			continue
		}
		fn := tm
		if proto == provider.Chat {
			fn, _ = tm["function"].(map[string]any)
		}
		if ps, _ := fn["parameters"].(map[string]any); ps != nil && provider.ObjectRoot(ps) {
			changed = true
		}
	}
	return changed
}

// ObjectRootsReq is a translated request whose tools' schemas have an
// object root, and whether any was changed.
func ObjectRootsReq(req *Request) (*Request, bool) {
	var tools []Tool
	for i, t := range req.Tools {
		s := ObjectSchema(t.Schema)
		if bytes.Equal(s, t.Schema) {
			continue
		}
		if tools == nil {
			tools = append([]Tool(nil), req.Tools...)
		}
		tools[i].Schema = s
	}
	if tools == nil {
		return req, false
	}
	r := *req
	r.Tools = tools
	return &r, true
}
