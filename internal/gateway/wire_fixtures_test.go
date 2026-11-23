package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// clearTestRests isolates tests that exercise account and model rests.
func clearTestRests(t *testing.T) {
	clear := func() {
		restingUntil.Lock()
		restingUntil.m, restingUntil.note = map[string]time.Time{}, map[string]Rest{}
		restingUntil.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// zhipuNoBalance is Zhipu's answer to a key whose account has no balance
// for the API asked, as @cleverpigo's editor showed it (429 · 余额不足…).
const zhipuNoBalance = `{"error":{"code":"1113","message":"余额不足或无可用资源包,请充值。"}}`

// sseData is each data line's JSON of a stream.
func sseData(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(string(body), "\n") {
		data, ok := strings.CutPrefix(line, "data:")
		data = strings.TrimSpace(data)
		if !ok || data == "[DONE]" || data == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(data), &m); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
		out = append(out, m)
	}
	return out
}

func writeCatalog(t *testing.T, data string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	if err := os.WriteFile(catalog.CachePath(), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
}

// chatSSE is a chat completions stream: text, then a call of tool (if any)
// with args, then finish.
func chatSSE(text, tool, args string) string {
	var b strings.Builder
	chunk := func(delta, finish string) {
		f := "null"
		if finish != "" {
			f = `"` + finish + `"`
		}
		b.WriteString(`data: {"id":"c","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":` + delta + `,"finish_reason":` + f + `}]}` + "\n\n")
	}
	chunk(`{"role":"assistant","content":""}`, "")
	if text != "" {
		chunk(`{"content":`+jsonStr(text)+`}`, "")
	}
	finish := "stop"
	if tool != "" {
		chunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"`+tool+`","arguments":""}}]}`, "")
		chunk(`{"tool_calls":[{"index":0,"function":{"arguments":`+jsonStr(args)+`}}]}`, "")
		finish = "tool_calls"
	}
	chunk(`{}`, finish)
	b.WriteString("data: [DONE]\n\n")
	return b.String()
}

func jsonStr(s string) string { b, _ := json.Marshal(s); return string(b) }

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
