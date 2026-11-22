package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A plugin serving a DeepSeek model can receive its reasoning history.
func TestDeepSeekPluginReplaysReasoning(t *testing.T) {
	t.Setenv("FAKE_DEEPSEEK", "1")
	var mu sync.Mutex
	var seen []string
	pid := besideFake(t, "otherco", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"`+pid+`/deepseek-v4-pro","max_tokens":64,"messages":[
		{"role":"user","content":"Is 91 prime?"},
		{"role":"assistant","content":[{"type":"thinking","thinking":"7*13=91.","signature":""},{"type":"text","text":"91 = 7 x 13."}]},
		{"role":"user","content":"And 97?"}]}`))
	req.Header.Set("Authorization", "Bearer magpie")
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 || !strings.Contains(seen[len(seen)-1], `"reasoning_content"`) {
		t.Errorf("a plugin on a custom API lost the turn's reasoning_content: %v", seen)
	}
}
