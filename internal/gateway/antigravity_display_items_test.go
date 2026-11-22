package gateway

import (
	"testing"

	"github.com/tidwall/gjson"
)

// displayItemsAsk is a Claude Code request with a tool whose display
// property is an untyped array of choices: items, with the choices as a
// string enum beside them. ferock on Discord sent such a request through
// a routing group of a remote magpie's Antigravity Gemini, and Google
// turned it away: 400 "GenerateContentRequest.tools[0].
// function_declarations[19].parameters.properties[display].items: field
// predicate failed: $type == Type.ARRAY". The tool's literal schema
// wasn't posted; this is the shape that error and the update that broke it
// (geminiToolTypes, which typed such a node from its enum) point to.
const displayItemsAsk = `{"model":"group/gemini-3-8-flash","max_tokens":32,"messages":[{"role":"user","content":"hi"}],
 "tools":[{"name":"show","description":"show rows","input_schema":{"type":"object","properties":{
   "display":{"description":"columns to display","items":{"type":"string"},"enum":["name","size","date"]},
   "filter":{"description":"a filter","properties":{"q":{"type":"string"}},"const":"x"},
   "limit":{"type":"integer"}},"required":["display"]}}]}`

// A Gemini model's untyped schema that has items is an array and one
// that has properties an object, whatever its enum or const says: typed
// from its values, the node went on with items on a string.
func TestGeminiToolTypesItemsBeforeEnum(t *testing.T) {
	out := geminiToolTypes([]byte(displayItemsAsk))
	props := gjson.GetBytes(out, "tools.0.input_schema.properties")
	if got := props.Get("display.type").String(); got != "array" {
		t.Errorf("display typed %q, want array: %s", got, props.Get("display").Raw)
	}
	if got := props.Get("filter.type").String(); got != "object" {
		t.Errorf("filter typed %q, want object: %s", got, props.Get("filter").Raw)
	}
	// an enum with no items or properties is still typed from its values
	enum := `{"model":"gemini-3.8-flash","tools":[{"name":"a","input_schema":{"type":"object","properties":{"m":{"enum":["a","b"]}}}}]}`
	if got := gjson.GetBytes(geminiToolTypes([]byte(enum)), "tools.0.input_schema.properties.m.type").String(); got != "string" {
		t.Errorf("enum typed %q, want string", got)
	}
}
