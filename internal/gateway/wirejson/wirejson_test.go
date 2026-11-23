package wirejson

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tidwall/gjson"
)

func TestHoldBodyAndFactsLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	body := []byte(`{"model":"gpt-5","content":"` + strings.Repeat("x", ValidMemoMin) + `"}`)

	HoldBody(ctx, body)
	if !IsHeldBody(body) {
		t.Fatal("expected body to be held")
	}
	StoreHeldFact(body, "memo-value")
	got, ok := HeldFact(body)
	if !ok || got != "memo-value" {
		t.Fatalf("HeldFact = (%v, %v), want (memo-value, true)", got, ok)
	}

	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for IsHeldBody(body) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if IsHeldBody(body) {
		t.Fatal("held body was not released after context cancel")
	}
	if _, ok := HeldFact(body); ok {
		t.Fatal("held fact leaked after body release")
	}
}

func TestBodyHasTextBodyAndSchemaTypes(t *testing.T) {
	big := []byte(strings.Repeat("a", 2000) + `"reasoning_effort":"high"`)
	if !BodyHas(big, `"reasoning_effort"`) || BodyHas(big, `"missing_key"`) {
		t.Fatal("BodyHas returned wrong result")
	}
	bad := []byte(`{"text":"bad\ud800surrogate"}`)
	fixed := TextBody(http.Header{"Content-Type": {"application/json"}}, bad)
	if string(fixed) != `{"text":"bad\ufffdsurrogate"}` {
		t.Fatalf("TextBody = %s", fixed)
	}
	root := gjson.Parse(`{"properties":{"name":{"minLength":1}}}`)
	ts := SchemaTypes(root, root.Get("properties.name"), 0)
	if !ts["string"] {
		t.Fatalf("SchemaTypes = %v, want string", ts)
	}
	patched := WithTypes([]byte(`{"a":{}}`), []TypeInsert{{At: 5, Typ: `"object"`}})
	if string(patched) != `{"a":{"type":"object"}}` {
		t.Fatalf("WithTypes = %s", patched)
	}
}

// A struct marks the fields it has seen in a word's bits, or in a slice
// when it has more than 64: a key twice is refused the same in either.
func TestDecodeJSONKeyTwice(t *testing.T) {
	var fields []reflect.StructField
	for i := range 70 {
		fields = append(fields, reflect.StructField{Name: fmt.Sprintf("F%d", i), Type: reflect.TypeFor[string](), Tag: reflect.StructTag(fmt.Sprintf(`json:"f%d"`, i))})
	}
	wide := reflect.StructOf(fields)
	for _, s := range []string{`{"f0":"a","f69":"b","f65":"c"}`, `{"f66":"a","f66":"b"}`, `{"f3":"a","F3":"b"}`, `{"f69":1}`} {
		got, want := reflect.New(wide).Interface(), reflect.New(wide).Interface()
		gerr, werr := decodeJSON([]byte(s), got), json.Unmarshal([]byte(s), want)
		if (gerr == nil) != (werr == nil) || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: decodeJSON %v %v, json.Unmarshal %v %v", s, got, gerr, want, werr)
		}
	}
	for _, s := range []string{`{"f66":"a","f66":"b"}`, `{"f3":"a","F3":"b"}`} {
		if err := fillJSON([]byte(s), reflect.New(wide).Elem(), false); err != errSlowJSON {
			t.Fatalf("%s: fillJSON %v, want errSlowJSON", s, err)
		}
	}
	type small struct {
		Model string `json:"model"`
	}
	for _, s := range []string{`{"model":"a","model":"b"}`, `{"Model":"a","MODEL":"b"}`} {
		if err := fillJSON([]byte(s), reflect.ValueOf(new(small)).Elem(), false); err != errSlowJSON {
			t.Fatalf("%s: fillJSON %v, want errSlowJSON", s, err)
		}
	}
}
