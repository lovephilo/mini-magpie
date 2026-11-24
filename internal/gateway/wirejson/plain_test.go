package wirejson

import (
	"encoding/json"
	"testing"
)

func TestMarshalPlainPreservesHTMLChars(t *testing.T) {
	out, err := MarshalPlain(map[string]any{"expr": "a < b && c > d"})
	if err != nil {
		t.Fatalf("MarshalPlain: %v", err)
	}
	if string(out) != `{"expr":"a < b && c > d"}` {
		t.Fatalf("got %s", out)
	}
}

func TestDecodeNumbersPreservesPrecision(t *testing.T) {
	var m map[string]any
	if err := DecodeNumbers([]byte(`{"id":9007199254740993}`), &m); err != nil {
		t.Fatalf("DecodeNumbers: %v", err)
	}
	n, ok := m["id"].(json.Number)
	if !ok || n.String() != "9007199254740993" {
		t.Fatalf("got %T %v", m["id"], m["id"])
	}
}
