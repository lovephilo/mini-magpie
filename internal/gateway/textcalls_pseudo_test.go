package gateway

import (
	"encoding/json"
	"testing"
)

// jsq is s as the JSON string a request's content carries it as.
func jsq(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Code Assist preserves a caller's literal tool-like text, including in
// the prior assistant turn. The plugin controls any vendor-specific cleanup.
func TestCodeAssistPluginPreservesToolLikeText(t *testing.T) {
	const raw = `<tool_call>{"name":"finish","arguments":{"result":"ready"}}</tool_call>`
	// The old native rewrite removed the tool-like text when the answer
	// repeated its result after the closing tag.
	want := "I'll finish now.\n" + raw + "\nReady."
	request := `{"model":"gemini-4-argon","max_tokens":100,"tools":[{"name":"finish","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"check it"},{"role":"assistant","content":` + jsq(want) + `},{"role":"user","content":"go on"}]}`
	r, err := parseAnthropic([]byte(request))
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Request struct {
			Contents []struct {
				Role  string
				Parts []struct{ Text string }
			}
		}
	}
	if err := json.Unmarshal(buildCodeAssistSent(r, "gemini-4-argon"), &env); err != nil {
		t.Fatal(err)
	}
	for _, c := range env.Request.Contents {
		if c.Role == "model" {
			if len(c.Parts) != 1 || c.Parts[0].Text != want {
				t.Fatalf("model history changed: %+v", c.Parts)
			}
			return
		}
	}
	t.Fatal("missing the model's prior turn")
}
