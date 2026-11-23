package protocol

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestOpenAIFormatAndFormatInBody(t *testing.T) {
	strict := true
	chatBody := []byte(`{"model":"m","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"hi"}],"response_format":{"type":"json_schema","json_schema":{"name":"Reply","schema":{"type":"object"},"strict":true}}}`)
	f := BodyFormat(provider.Chat, chatBody)
	if f == nil || f.Type != "json_schema" || f.Name != "Reply" || f.Strict == nil || *f.Strict != strict {
		t.Fatalf("BodyFormat = %+v", f)
	}
	if resp := f.Responses(); resp["type"] != "json_schema" || resp["name"] != "Reply" {
		t.Fatalf("Responses = %+v", resp)
	}
	if ch := f.Chat(); ch["type"] != "json_schema" {
		t.Fatalf("Chat = %+v", ch)
	}

	downgraded, ok := FormatInBody(provider.Chat, chatBody, true)
	if !ok || gjson.GetBytes(downgraded, "response_format.type").String() != "json_object" {
		t.Fatalf("FormatInBody(object=true) = %v, %s", ok, downgraded)
	}
	if !strings.Contains(gjson.GetBytes(downgraded, "messages.0.content").String(), "JSON schema") {
		t.Fatalf("system prompt missing schema instruction: %s", downgraded)
	}

	removed, ok := FormatInBody(provider.Chat, chatBody, false)
	if !ok || gjson.GetBytes(removed, "response_format").Exists() {
		t.Fatalf("FormatInBody(object=false) = %v, %s", ok, removed)
	}
	if !RefusesFormat(400, []byte(`{"error":"response_format json_schema unsupported"}`)) {
		t.Fatal("RefusesFormat did not match 400 response_format refusal")
	}
}

func TestWholeAsStreamAndCitationFiltering(t *testing.T) {
	chatWhole := []byte(`{"id":"c1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`)
	rec := httptest.NewRecorder()
	if !WholeAsStream(rec, provider.Chat, chatWhole) {
		t.Fatal("WholeAsStream(Chat) returned false")
	}
	if !strings.Contains(rec.Body.String(), `"chat.completion.chunk"`) || !strings.Contains(rec.Body.String(), "data: [DONE]") {
		t.Fatalf("Chat stream = %s", rec.Body.String())
	}

	if !AnnotationLacksOffsets(json.RawMessage(`{"type":"url_citation","url":"https://example.com"}`)) {
		t.Fatal("offsetless url_citation should be flagged")
	}
	if AnnotationLacksOffsets(json.RawMessage(`{"type":"url_citation","url":"https://example.com","start_index":0,"end_index":5}`)) {
		t.Fatal("url_citation with offsets should be kept")
	}
	if !IsToolName(json.RawMessage(`"read_file"`)) || IsToolName(json.RawMessage(`null`)) {
		t.Fatal("IsToolName mismatch")
	}
}

func TestGeminiToolTypesAndSchemaShapes(t *testing.T) {
	if !GeminiNamed("google/gemini-3.8-flash") || GeminiNamed("claude-sonnet-5") {
		t.Fatal("GeminiNamed mismatch")
	}
	body := []byte(`{"model":"google/gemini-3.8-flash","tools":[{"type":"function","function":{"name":"t","parameters":{"properties":{"x":{"x-custom":true},"arr":{"items":true}}}}}]}`)
	out := GeminiToolTypes(body, nil)
	if strings.Contains(string(out), `"x-custom"`) {
		t.Fatalf("x- extension keyword remained: %s", out)
	}
	if gjson.GetBytes(out, "tools.0.function.parameters.type").String() != "object" {
		t.Fatalf("root schema missing type=object: %s", out)
	}
	if gjson.GetBytes(out, "tools.0.function.parameters.properties.x.type").String() != "string" {
		t.Fatalf("untyped leaf missing type=string: %s", out)
	}
	if gjson.GetBytes(out, "tools.0.function.parameters.properties.arr.items.type").String() != "string" {
		t.Fatalf("boolean true items schema not shaped and typed: %s", out)
	}
}
