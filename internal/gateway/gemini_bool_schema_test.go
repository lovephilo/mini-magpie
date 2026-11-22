package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestGeminiToolTypesDropsBooleansAndXKeys(t *testing.T) {
	body := []byte(`{"model":"google/gemini-3.8-flash","tools":[{"type":"function","function":{"name":"w","parameters":{"type":"object",
	"properties":{"x-region":{"type":"string","x-mcp-header":"Region"},"rows":{"type":"array","items":{"type":"array","items":true}},
	"gone":false,"u":{"anyOf":[false,{"type":"string"}]}},"additionalProperties":false}}},
	{"type":"function","function":{"name":"plain","parameters":{"type":"object",  "properties":{"a":{"type":"string"}}}}}]}`)
	out := geminiToolTypes(body)
	if !json.Valid(out) {
		t.Fatalf("invalid: %s", out)
	}
	p := gjson.GetBytes(out, "tools.0.function.parameters")
	if strings.Contains(p.Raw, "x-mcp-header") || strings.Contains(p.Raw, "true") || p.Get("properties.gone").Exists() {
		t.Errorf("left in: %s", p.Raw)
	}
	if p.Get("properties.x-region.type").String() != "string" || p.Get("additionalProperties").Raw != "false" {
		t.Errorf("lost: %s", p.Raw)
	}
	if it := p.Get("properties.rows.items.items"); !it.IsObject() {
		t.Errorf("items.items: %s", it.Raw)
	}
	if u := p.Get("properties.u.anyOf").Array(); len(u) != 1 {
		t.Errorf("u: %s", p.Get("properties.u").Raw)
	}
	if !strings.Contains(string(out), `{"type":"object",  "properties":{"a":{"type":"string"}}}`) {
		t.Errorf("an untouched schema was written again: %s", out)
	}
	// another model's body goes as it came
	other := []byte(strings.Replace(string(body), "google/gemini-3.8-flash", "gpt-5.5", 1))
	if string(geminiToolTypes(other)) != string(other) {
		t.Error("a non-Gemini body was changed")
	}
}

// Gemini relays keep the type that Vertex requires for a nullable schema.
func TestGeminiTypesOtherVendorsKeepTheirs(t *testing.T) {
	body := []byte(`{"model":"gemini-3.8-flash","tools":[{"type":"function","function":{"name":"f","parameters":{"type":"object","properties":{"p":{"anyOf":[{"type":"string"},{"type":"null"}]}}}}}]}`)
	if got := geminiToolTypes(body); !strings.Contains(string(got), `"p":{"type":"string","anyOf"`) {
		t.Errorf("the union lost its type: %s", got)
	}
}
