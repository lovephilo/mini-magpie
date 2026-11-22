package gateway

import (
	"encoding/json"
	"testing"
)

// geminiModelLast is the API's refusal of a history ending with the model's turn.
const geminiModelLast = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Requests ending with a model turn are not supported.\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"

// lastTurn is the role and text of a Gemini request's last content.
func lastTurn(t *testing.T, contents any) (role, text string) {
	t.Helper()
	b, _ := json.Marshal(contents)
	var cs []struct {
		Role  string `json:"role"`
		Parts []struct {
			Text string `json:"text"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(b, &cs); err != nil || len(cs) == 0 {
		t.Fatalf("contents %s", b)
	}
	last := cs[len(cs)-1]
	for _, p := range last.Parts {
		text += p.Text
	}
	return last.Role, text
}

// The Gemini and Code Assist builders append a user turn when the
// history ends with the model. For compaction, the final user turn asks
// for the summary.
func TestGeminiContentsNeverEndWithModel(t *testing.T) {
	said := []Message{
		{Role: "user", Parts: []Part{{Kind: Text, Text: "fix the bug"}}},
		{Role: "assistant", Parts: []Part{{Kind: Thinking, Text: "looking"}, {Kind: Text, Text: "Fixed it in main.go."}}},
	}
	builders := map[string]func(r *Request) any{
		"gemini": func(r *Request) any {
			b, err := buildGemini(r, "gemini-3.8-flash")
			if err != nil {
				t.Fatal(err)
			}
			var q map[string]any
			json.Unmarshal(b, &q)
			return q["contents"]
		},
	}
	for _, model := range []string{"gemini-3.8-flash", "claude-sonnet-4-6"} {
		builders["code assist "+model] = func(r *Request) any {
			var q struct {
				Request map[string]any `json:"request"`
			}
			json.Unmarshal(buildCodeAssistSent(r, model), &q)
			return q.Request["contents"]
		}
	}
	for name, build := range builders {
		for _, c := range []struct {
			name, system, want string
		}{
			{"a turn", "You are Codex.", continueText},
			{"a compaction asked in the system prompt", "You are a helpful AI assistant tasked with summarizing conversations.", compactLastText},
		} {
			role, text := lastTurn(t, build(&Request{System: c.system, Messages: said}))
			if role != "user" || text != c.want {
				t.Errorf("%s, %s: ends with %s %q, want user %q", name, c.name, role, text, c.want)
			}
		}
		// a conversation that already ends with the user's turn is sent as it is
		asked := append(said[:2:2], Message{Role: "user", Parts: []Part{{Kind: Text, Text: "and the test?"}}})
		if role, text := lastTurn(t, build(&Request{Messages: asked})); role != "user" || text != "and the test?" {
			t.Errorf("%s: a user-ended conversation ends with %s %q", name, role, text)
		}
	}
}

// Gemini builders keep parallel tool responses together and place the
// user's follow-up in a separate turn (#1533).
func TestGeminiToolResponseTurnHoldsNoText(t *testing.T) {
	r := &Request{Messages: []Message{
		{Role: "user", Parts: []Part{{Kind: Text, Text: "Read a sample file."}}},
		{Role: "assistant", Parts: []Part{
			{Kind: ToolCall, ID: "call_diagnostic_1", Name: "read_sample", Args: json.RawMessage(`{"path":"sample.txt"}`)},
			{Kind: ToolCall, ID: "call_2", Name: "read_sample", Args: json.RawMessage(`{"path":"other.txt"}`)},
		}},
		{Role: "user", Parts: []Part{
			{Kind: ToolResult, CallID: "call_diagnostic_1", Text: "Sample file content: hello.", Images: []Part{{Kind: Image, MediaType: "image/png", Data: "iVBORw0KGgo="}}},
			{Kind: ToolResult, CallID: "call_2", Text: "other"},
			{Kind: Text, Text: codexCompactPrompt},
		}},
	}}
	sent := map[string][]byte{}
	sent["gemini"], _ = buildGemini(r, "gemini-3.8-flash")
	var envelope struct {
		Request json.RawMessage `json:"request"`
	}
	json.Unmarshal(buildCodeAssistSent(r, "gemini-3.8-flash"), &envelope)
	sent["code assist"] = envelope.Request
	for name, b := range sent {
		var q struct {
			Contents []struct {
				Role  string           `json:"role"`
				Parts []map[string]any `json:"parts"`
			} `json:"contents"`
		}
		if err := json.Unmarshal(b, &q); err != nil || len(q.Contents) != 4 {
			t.Errorf("%s: want 4 turns, got %s", name, b)
			continue
		}
		tools, said := q.Contents[2], q.Contents[3]
		if tools.Role != "user" || len(tools.Parts) != 3 || tools.Parts[0]["functionResponse"] == nil || tools.Parts[1]["inlineData"] == nil || tools.Parts[2]["functionResponse"] == nil {
			t.Errorf("%s: the tools' turn is %v", name, tools)
		}
		if said.Role != "user" || len(said.Parts) != 1 || said.Parts[0]["text"] != codexCompactPrompt {
			t.Errorf("%s: the user's turn after it is %v", name, said)
		}
	}
}
