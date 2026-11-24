package wirejson

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCarries(t *testing.T) {
	if Carries(nil) || Carries(json.RawMessage("")) || Carries(json.RawMessage("  null \n")) {
		t.Fatal("empty/null should not carry")
	}
	if !Carries(json.RawMessage(`"err"`)) || !Carries(json.RawMessage(`{}`)) {
		t.Fatal("non-null JSON should carry")
	}
}

func TestWithFieldsAndWithoutFields(t *testing.T) {
	in := []byte(`{"model":"a","enable_thinking":true,"text":"x < y & z > 0"}`)
	got := WithFields(in, map[string]any{"speed": "fast"})
	if !bytes.Contains(got, []byte(`"text":"x < y & z > 0"`)) {
		t.Fatalf("WithFields escaped HTML unexpectedly: %s", got)
	}
	if !bytes.Contains(got, []byte(`"speed":"fast"`)) {
		t.Fatalf("WithFields missing added field: %s", got)
	}

	stripped := WithoutFields(in, "enable_thinking")
	if bytes.Contains(stripped, []byte("enable_thinking")) {
		t.Fatalf("WithoutFields did not drop field: %s", stripped)
	}
	// Fast path returns exact input slice when none of the fields exist.
	same := WithoutFields(in, "not_present")
	if &same[0] != &in[0] {
		t.Fatalf("WithoutFields allocated when field absent")
	}
}

func TestWithMembers(t *testing.T) {
	in := []byte(`{"model":"gpt-5","reasoning":{"effort":"high","context":"all_turns"},"keep":1}`)
	out := WithMembers(in, map[string][]byte{"reasoning": []byte(`{"effort":"high"}`)})
	want := `{"model":"gpt-5","reasoning":{"effort":"high"},"keep":1}`
	if string(out) != want {
		t.Fatalf("WithMembers = %s, want %s", out, want)
	}
}

func TestRewriteModel(t *testing.T) {
	in := []byte(`{"z":1,"model":"old-model","a":"<tag>&"}`)
	same := RewriteModel(in, "old-model")
	if &same[0] != &in[0] {
		t.Fatalf("RewriteModel rewrote unchanged model")
	}
	out := RewriteModel(in, "new-model")
	want := `{"z":1,"model":"new-model","a":"<tag>&"}`
	if string(out) != want {
		t.Fatalf("RewriteModel = %s, want %s", out, want)
	}
}
