package gateway

import (
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A relay in front of Azure or OpenAI, which magpie can't tell from any
// other, answers the summary request with Azure's 400: it is asked again
// with the conversation as text, as a 404 is (#866), and the compaction
// completes.
func TestCodexCompactItemNotFoundAsksAgainAsText(t *testing.T) {
	f := &fake{t: t, reply: sse(
		`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"SUMMARY"}]}}`,
		`data: {"type":"response.completed","response":{"id":"resp_p","status":"completed","output":[]}}`)}
	f.refuse = func(body []byte) (int, string) {
		if strings.Contains(string(body), `"rs_1"`) {
			return 400, `{"error":{"code":null,"message":"Item with id 'rs_1' not found. Items are not persisted when ` + "`store`" + ` is set to false.","param":null,"type":"invalid_request_error"}}`
		}
		return 0, ""
	}
	setup(t, provider.Responses, f)
	code, body := codexPost(t, compact404Request)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if got := compactedText(t, body); got != "SUMMARY" {
		t.Errorf("summary %q", got)
	}
	if !strings.Contains(string(f.got), "fix the login bug") || strings.Contains(string(f.got), `"rs_1"`) {
		t.Errorf("asked again with: %s", f.got)
	}
}

// Any other 400 still goes back to Codex as it came.
func TestCodexCompactOther400Stays(t *testing.T) {
	f := &fake{t: t, refuse: func([]byte) (int, string) {
		return 400, `{"error":{"message":"Invalid value for 'reasoning.effort'","type":"invalid_request_error"}}`
	}}
	setup(t, provider.Responses, f)
	code, body := codexPost(t, compact404Request)
	if code != 400 || f.calls != 1 {
		t.Errorf("%d %s (calls %d)", code, body, f.calls)
	}
}
