// Package wirejson provides fast, allocation-conscious JSON scanning,
// partial decoding, UTF-8/surrogate sanitization, held-body sharing, and
// JSON Schema type inference for gateway request/response payloads.
package wirejson

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"unsafe"

	"github.com/tidwall/gjson"
)

const (
	// ValidMemoMin is the minimum body size memoized by longBody and holdBody.
	ValidMemoMin = validMemoMin
	// HeldBodiesMost bounds how many request bodies HoldBody shares at once.
	HeldBodiesMost = heldBodiesMost
)

// Decode unmarshals JSON data into dst using the fast partial scanner when
// applicable, falling back to encoding/json for edge cases.
func Decode(data []byte, dst any) error { return decodeJSON(data, dst) }

// DecodeView decodes JSON data into dst with zero-copy raw views into data.
func DecodeView(data []byte, dst any) error { return decodeJSONView(data, dst) }

// ModelOf extracts the top-level "model" string field from a JSON request body.
func ModelOf(body []byte) string {
	var v struct {
		Model string `json:"model"`
	}
	_ = decodeJSON(body, &v)
	return v.Model
}

// StreamOf reports whether a JSON request body asks for a streamed reply.
func StreamOf(body []byte) bool {
	var v struct {
		Stream bool `json:"stream"`
	}
	_ = decodeJSON(body, &v)
	return v.Stream
}

// Valid reports whether data is valid JSON.
func Valid(data []byte) bool { return jsonValid(data) }

// HoldBody shares body's bytes with Decode and per-body memo caches until ctx
// is done.
func HoldBody(ctx context.Context, body []byte) { holdBody(ctx, body) }

// SetCheckHeldBody installs a verification hook invoked on HoldBody and its
// release, returning a restore function.
func SetCheckHeldBody(fn func(body []byte) (released func())) (restore func()) {
	return checkHeldBody.Set(fn)
}

// HasCheckHeldBody reports whether a held-body integrity guard is installed.
func HasCheckHeldBody() bool { return checkHeldBody.IsSet() }

// HeldCount returns how many bodies HoldBody currently tracks.
func HeldCount() int {
	if l := heldBodies.list.Load(); l != nil {
		return len(*l)
	}
	return 0
}

// IsHeldBody reports whether body's backing slice is currently listed in HoldBody.
func IsHeldBody(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	l := heldBodies.list.Load()
	if l == nil {
		return false
	}
	key := unsafe.SliceData(body)
	for _, b := range *l {
		if unsafe.SliceData(b) == key {
			return true
		}
	}
	return false
}

// HeldFact returns the memoized opaque fact stored for a held body, if any.
func HeldFact(body []byte) (any, bool) {
	if len(body) == 0 {
		return nil, false
	}
	key := unsafe.SliceData(body)
	heldBodies.Lock()
	v, ok := heldBodies.facts[key]
	heldBodies.Unlock()
	return v, ok
}

// StoreHeldFact attaches an opaque fact to body if body is currently held
// whole by HoldBody.
func StoreHeldFact(body []byte, v any) {
	if len(body) == 0 {
		return
	}
	key := unsafe.SliceData(body)
	heldBodies.Lock()
	defer heldBodies.Unlock()
	if l := heldBodies.list.Load(); l != nil {
		for _, b := range *l {
			if unsafe.SliceData(b) == key && len(b) == len(body) {
				if heldBodies.facts == nil {
					heldBodies.facts = map[*byte]any{}
				}
				heldBodies.facts[key] = v
				break
			}
		}
	}
}

func RawObject(data []byte) (map[string]json.RawMessage, error) { return rawObject(data) }
func RawArray(data []byte) ([]json.RawMessage, error)           { return rawArray(data) }
func SkipJSONSpace(data []byte, i int) int                      { return skipJSONSpace(data, i) }
func TrimJSON(data []byte) []byte                               { return trimJSON(data) }
func EachMember(obj []byte, f func(key, val []byte) bool)       { eachMember(obj, f) }
func EachMemberAt(obj []byte, f func(k0, k1, v0, v1 int) bool)  { eachMemberAt(obj, f) }
func EachElement(arr []byte, f func(el []byte) bool)            { eachElement(arr, f) }
func ElementsOf(raw []byte) []json.RawMessage                   { return elementsOf(raw) }
func InputList(raw json.RawMessage) ([]json.RawMessage, bool)   { return inputList(raw) }
func SkipJSONValue(data []byte, i int) int                      { return skipJSONValue(data, i) }
func KeyName(key []byte) ([]byte, bool)                         { return keyName(key) }
func UnquoteJSON(q []byte) (string, bool)                       { return unquoteJSON(q) }
func Hex4(s []byte) rune                                        { return hex4(s) }
func TopMember(body []byte, key string) ([]byte, bool, bool)    { return topMember(body, key) }
func WithoutTopMember(body []byte, key string) []byte           { return withoutTopMember(body, key) }
func MemberOf(obj []byte, key string) ([]byte, bool)            { return memberOf(obj, key) }
func KeyIs(quoted []byte, key string) bool                      { return keyIs(quoted, key) }

// StringIs reports whether JSON string token q equals s, unquoting only when q
// contains backslash escapes.
func StringIs(q []byte, s string) bool {
	if len(q) == len(s)+2 && q[0] == '"' && string(q[1:len(q)-1]) == s {
		return true
	}
	if len(q) == 0 || q[0] != '"' || bytes.IndexByte(q, '\\') < 0 {
		return false
	}
	u, ok := unquoteJSON(q)
	return ok && u == s
}
func StringBytes(raw []byte) ([]byte, bool)                   { return stringBytes(raw) }
func PlainASCII(s []byte) bool                                { return plainASCII(s) }
func HasPrefix(b []byte, prefix string) bool                  { return hasPrefix(b, prefix) }
func SafeID(id []byte) bool                                   { return safeID(id) }
func InputItems(body []byte, f func(item []byte) bool) bool   { return inputItems(body, f) }
func AnyInputItem(body []byte, f func(item []byte) bool) bool { return anyInputItem(body, f) }
func MemberOrNil(it []byte, key string) []byte                { return memberOrNil(it, key) }
func MarshalRaw(v any, escapeHTML bool) ([]byte, bool)        { return marshalRaw(v, escapeHTML) }

// MarshalJSON is json.Marshal with a fast raw-slice path that preserves
// standard HTML escaping.
func MarshalJSON(v any) ([]byte, error) {
	if b, ok := marshalRaw(v, true); ok {
		return b, nil
	}
	return json.Marshal(v)
}

// MarshalPlain is json.Marshal leaving <, > and & unescaped.
func MarshalPlain(v any) ([]byte, error) {
	if b, ok := marshalRaw(v, false); ok {
		return b, nil
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// DecodeNumbers decodes b into v preserving JSON numbers as json.Number.
func DecodeNumbers(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(v)
}
func AppendJSONKey(dst []byte, key string, escapeHTML bool) ([]byte, bool) {
	return appendJSONKey(dst, key, escapeHTML)
}
func AppendRawJSON(dst []byte, raw json.RawMessage, escapeHTML bool) ([]byte, bool) {
	return appendRawJSON(dst, raw, escapeHTML)
}
func GetIn(body []byte, path string) gjson.Result                  { return getIn(body, path) }
func MarshalBody(out map[string]any, spent string) ([]byte, error) { return marshalBody(out, spent) }
func MarshalSized(v any) ([]byte, error)                           { return marshalSized(v) }
func JSONSize(v any) (int, bool)                                   { return jsonSize(v) }

func BodyHas(b []byte, sep string) bool          { return bodyHas(b, sep) }
func BodyIndex(b []byte, sep string) int         { return bodyIndex(b, sep) }
func BodyHasBytes(b, sep []byte) bool            { return bodyHasBytes(b, sep) }
func BodyIndexBytes(b, sep []byte) int           { return bodyIndexBytes(b, sep) }
func TextBody(h http.Header, body []byte) []byte { return textBody(h, body) }

func WithTypes(body []byte, ins []TypeInsert) []byte              { return withTypes(body, ins) }
func ValuesType(vals []gjson.Result) string                       { return valuesType(vals) }
func SchemaTypes(root, s gjson.Result, depth int) map[string]bool { return schemaTypes(root, s, depth) }
func KeywordType(s gjson.Result) string                           { return keywordType(s) }
