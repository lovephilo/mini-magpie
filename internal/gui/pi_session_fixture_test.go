package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePiSession(t *testing.T, home, id, cwd, model, userText, assistantText, title string, at time.Time, in, out int) string {
	t.Helper()
	ts := at.UTC().Format("2006-01-02T15:04:05.000Z")
	name := at.UTC().Format("2006-01-02T15-04-05-000Z") + "_" + id + ".jsonl"
	p := filepath.Join(home, ".pi", "agent", "sessions", "--work--", name)
	lines := []any{
		map[string]any{"type": "session", "version": 3, "id": id, "timestamp": ts, "cwd": cwd},
	}
	if userText != "" {
		lines = append(lines, map[string]any{
			"type": "message", "id": "u-" + id, "parentId": nil, "timestamp": ts,
			"message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": userText}}},
		})
	}
	if model != "" {
		content := []any{}
		if assistantText != "" {
			content = append(content, map[string]any{"type": "text", "text": assistantText})
		}
		lines = append(lines, map[string]any{
			"type": "message", "id": "a-" + id, "parentId": "u-" + id, "timestamp": ts,
			"message": map[string]any{
				"role": "assistant", "provider": "anthropic", "model": model, "content": content, "stopReason": "stop",
				"usage": map[string]int{"input": in, "output": out, "cacheRead": 0, "cacheWrite": 0, "totalTokens": in + out},
			},
		})
	}
	if title != "" {
		lines = append(lines, map[string]any{"type": "session_info", "id": "i-" + id, "parentId": "a-" + id, "timestamp": ts, "name": title})
	}
	var data []byte
	for _, l := range lines {
		b, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, b...), '\n')
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(p, at, at)
	return p
}
