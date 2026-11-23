package wirejson

import (
	"bytes"
	"net/url"
	"sort"
	"strings"

	"github.com/tidwall/gjson"
)

// withTypes is body with each insert's type written after its schema's
// opening brace; a brace named twice gets it once.
func withTypes(body []byte, ins []TypeInsert) []byte {
	if len(ins) == 0 {
		return body
	}
	sort.SliceStable(ins, func(i, j int) bool { return ins[i].At < ins[j].At })
	var out bytes.Buffer
	out.Grow(len(body) + len(ins)*24)
	last := -1
	for _, in := range ins {
		if in.At == last {
			continue
		}
		start := last + 1
		out.Write(body[start : in.At+1])
		out.WriteString(`"type":` + in.Typ)
		if !emptyObjectAt(body, in.At) {
			out.WriteByte(',')
		}
		last = in.At
	}
	out.Write(body[last+1:])
	return out.Bytes()
}

// emptyObjectAt is whether the object opening at body[at] is {}, spaces
// aside: a type written into it has nothing after it to be parted from.
func emptyObjectAt(body []byte, at int) bool {
	for i := at + 1; i < len(body); i++ {
		switch body[i] {
		case ' ', '\t', '\n', '\r':
			continue
		case '}':
			return true
		}
		return false
	}
	return false
}

// TypeInsert describes a JSON Schema type field to insert immediately after
// the opening brace at byte offset At.
type TypeInsert struct {
	At  int    // the schema's opening brace
	Typ string // the type as JSON: "string", or ["string","null"]
}

// valuesType is the JSON Schema type all of vals have, "" when there are
// none or they differ; whole numbers among fractions make them number.
func valuesType(vals []gjson.Result) string {
	t := ""
	for _, v := range vals {
		var vt string
		switch v.Type {
		case gjson.String:
			vt = "string"
		case gjson.True, gjson.False:
			vt = "boolean"
		case gjson.Number:
			vt = "integer"
			if strings.ContainsAny(v.Raw, ".eE") {
				vt = "number"
			}
		default:
			return ""
		}
		switch {
		case t == "" || t == vt:
			t = vt
		case t == "integer" && vt == "number" || t == "number" && vt == "integer":
			t = "number"
		default:
			return ""
		}
	}
	return t
}

// refTarget is the schema a local $ref ("#", "#/$defs/x") names in root.
func refTarget(root gjson.Result, ref string) (gjson.Result, bool) {
	if ref != "#" && !strings.HasPrefix(ref, "#/") {
		return gjson.Result{}, false
	}
	cur := root
	for _, tok := range strings.Split(ref, "/")[1:] {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		if u, err := url.PathUnescape(tok); err == nil {
			tok = u
		}
		if !cur.IsObject() && !cur.IsArray() {
			return gjson.Result{}, false
		}
		cur = cur.Get(gjson.Escape(tok))
		if !cur.Exists() {
			return gjson.Result{}, false
		}
	}
	return cur, true
}

// schemaTypes is the set of types s can have, as its type, its keywords,
// its values or its branches (through their $refs) say; nil when they
// don't say.
func schemaTypes(root, s gjson.Result, depth int) map[string]bool {
	if depth > 16 || !s.IsObject() {
		return nil
	}
	ts := map[string]bool{}
	if t := s.Get("type"); t.Exists() {
		for _, v := range t.Array() {
			ts[v.String()] = true
		}
		return ts
	}
	if ref := s.Get(`\$ref`); ref.Type == gjson.String {
		if t, ok := refTarget(root, ref.String()); ok {
			return schemaTypes(root, t, depth+1)
		}
		return nil
	}
	if e := s.Get("enum"); e.IsArray() || s.Get("const").Exists() {
		vals := e.Array()
		if c := s.Get("const"); c.Exists() {
			vals = []gjson.Result{c}
		}
		for _, v := range vals {
			switch v.Type {
			case gjson.String:
				ts["string"] = true
			case gjson.True, gjson.False:
				ts["boolean"] = true
			case gjson.Null:
				ts["null"] = true
			case gjson.Number:
				if strings.ContainsAny(v.Raw, ".eE") {
					ts["number"] = true
				} else {
					ts["integer"] = true
				}
			default:
				if v.IsArray() {
					ts["array"] = true
				} else {
					ts["object"] = true
				}
			}
		}
		return ts
	}
	// a branch that says nothing makes oneOf and anyOf anything; allOf
	// is what its branches that do say
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		bs := s.Get(k)
		if !bs.IsArray() {
			continue
		}
		known := false
		for _, b := range bs.Array() {
			bt := schemaTypes(root, b, depth+1)
			if len(bt) == 0 && k != "allOf" {
				return nil
			}
			for t := range bt {
				ts[t] = true
				known = true
			}
		}
		if known {
			return ts
		}
	}
	t := keywordType(s)
	if t == "" {
		return nil
	}
	ts[t] = true
	return ts
}

// keywordType is the type schema s's keywords say (properties: object,
// items: array, pattern: string, minimum: number), "" when they say none.
// An object's or an array's keywords come first: they hold schemas of
// their own, which a validator reads only under that type.
func keywordType(s gjson.Result) string {
	has := func(keys ...string) bool {
		for _, k := range keys {
			if s.Get(k).Exists() {
				return true
			}
		}
		return false
	}
	switch {
	case has("properties", "required", "additionalProperties", "patternProperties", "minProperties", "maxProperties", "propertyNames", "dependentRequired", "dependentSchemas", "unevaluatedProperties"):
		return "object"
	case has("items", "prefixItems", "minItems", "maxItems", "uniqueItems", "contains", "unevaluatedItems"):
		return "array"
	case has("minLength", "maxLength", "pattern", "format", "contentEncoding", "contentMediaType"):
		return "string"
	case has("minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"):
		return "number"
	}
	return ""
}
