package gateway

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/tidwall/gjson"
)

// Package-internal bridge to internal/gateway/wirejson so existing gateway
// files and tests keep concise call sites while new subpackages import
// internal/gateway/wirejson directly.
const (
	validMemoMin   = wirejson.ValidMemoMin
	heldBodiesMost = wirejson.HeldBodiesMost
)

type typeInsert = wirejson.TypeInsert

func decodeJSON(data []byte, dst any) error     { return wirejson.Decode(data, dst) }
func decodeJSONView(data []byte, dst any) error { return wirejson.DecodeView(data, dst) }
func jsonValid(data []byte) bool                { return wirejson.Valid(data) }
func holdBody(ctx context.Context, body []byte) { wirejson.HoldBody(ctx, body) }

func rawObject(data []byte) (map[string]json.RawMessage, error) { return wirejson.RawObject(data) }
func rawArray(data []byte) ([]json.RawMessage, error)           { return wirejson.RawArray(data) }
func skipJSONSpace(data []byte, i int) int                      { return wirejson.SkipJSONSpace(data, i) }
func trimJSON(data []byte) []byte                               { return wirejson.TrimJSON(data) }
func eachMember(obj []byte, f func(key, val []byte) bool)       { wirejson.EachMember(obj, f) }
func eachMemberAt(obj []byte, f func(k0, k1, v0, v1 int) bool)  { wirejson.EachMemberAt(obj, f) }
func eachElement(arr []byte, f func(el []byte) bool)            { wirejson.EachElement(arr, f) }
func elementsOf(raw []byte) []json.RawMessage                   { return wirejson.ElementsOf(raw) }
func inputList(raw json.RawMessage) ([]json.RawMessage, bool)   { return wirejson.InputList(raw) }
func skipJSONValue(data []byte, i int) int                      { return wirejson.SkipJSONValue(data, i) }
func keyName(key []byte) ([]byte, bool)                         { return wirejson.KeyName(key) }
func unquoteJSON(q []byte) (string, bool)                       { return wirejson.UnquoteJSON(q) }
func topMember(body []byte, key string) ([]byte, bool, bool)    { return wirejson.TopMember(body, key) }
func withoutTopMember(body []byte, key string) []byte           { return wirejson.WithoutTopMember(body, key) }
func memberOf(obj []byte, key string) ([]byte, bool)            { return wirejson.MemberOf(obj, key) }
func keyIs(quoted []byte, key string) bool                      { return wirejson.KeyIs(quoted, key) }
func jsonStringIs(q []byte, s string) bool                      { return wirejson.StringIs(q, s) }
func stringBytes(raw []byte) ([]byte, bool)                     { return wirejson.StringBytes(raw) }
func plainASCII(s []byte) bool                                  { return wirejson.PlainASCII(s) }
func hasPrefix(b []byte, prefix string) bool                    { return wirejson.HasPrefix(b, prefix) }
func safeID(id []byte) bool                                     { return wirejson.SafeID(id) }
func inputItems(body []byte, f func(item []byte) bool) bool     { return wirejson.InputItems(body, f) }
func anyInputItem(body []byte, f func(item []byte) bool) bool   { return wirejson.AnyInputItem(body, f) }
func memberOrNil(it []byte, key string) []byte                  { return wirejson.MemberOrNil(it, key) }
func marshalRaw(v any, escapeHTML bool) ([]byte, bool)          { return wirejson.MarshalRaw(v, escapeHTML) }
func marshalJSON(v any) ([]byte, error)                         { return wirejson.MarshalJSON(v) }
func marshalPlain(v any) ([]byte, error)                        { return wirejson.MarshalPlain(v) }
func decodeNumbers(b []byte, v any) error                       { return wirejson.DecodeNumbers(b, v) }
func appendJSONKey(dst []byte, key string, escapeHTML bool) ([]byte, bool) {
	return wirejson.AppendJSONKey(dst, key, escapeHTML)
}
func appendRawJSON(dst []byte, raw json.RawMessage, escapeHTML bool) ([]byte, bool) {
	return wirejson.AppendRawJSON(dst, raw, escapeHTML)
}
func getIn(body []byte, path string) gjson.Result { return wirejson.GetIn(body, path) }
func marshalBody(out map[string]any, spent string) ([]byte, error) {
	return wirejson.MarshalBody(out, spent)
}
func marshalSized(v any) ([]byte, error) { return wirejson.MarshalSized(v) }
func jsonSize(v any) (int, bool)         { return wirejson.JSONSize(v) }

func bodyHas(b []byte, sep string) bool          { return wirejson.BodyHas(b, sep) }
func bodyIndex(b []byte, sep string) int         { return wirejson.BodyIndex(b, sep) }
func bodyHasBytes(b, sep []byte) bool            { return wirejson.BodyHasBytes(b, sep) }
func bodyIndexBytes(b, sep []byte) int           { return wirejson.BodyIndexBytes(b, sep) }
func textBody(h http.Header, body []byte) []byte { return wirejson.TextBody(h, body) }
func carries(raw json.RawMessage) bool           { return wirejson.Carries(raw) }
func withFields(body []byte, fields map[string]any) []byte {
	return wirejson.WithFields(body, fields)
}
func withoutFields(body []byte, fields ...string) []byte {
	return wirejson.WithoutFields(body, fields...)
}
func withMembers(body []byte, set map[string][]byte) []byte {
	return wirejson.WithMembers(body, set)
}
func rewriteModel(body []byte, model string) []byte { return wirejson.RewriteModel(body, model) }
func modelOf(body []byte) string                    { return wirejson.ModelOf(body) }
func streamOf(body []byte) bool                     { return wirejson.StreamOf(body) }

func withTypes(body []byte, ins []typeInsert) []byte { return wirejson.WithTypes(body, ins) }
func valuesType(vals []gjson.Result) string          { return wirejson.ValuesType(vals) }
func schemaTypes(root, s gjson.Result, depth int) map[string]bool {
	return wirejson.SchemaTypes(root, s, depth)
}
func keywordType(s gjson.Result) string { return wirejson.KeywordType(s) }
