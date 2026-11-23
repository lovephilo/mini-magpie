package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

type piCallSpec struct {
	entryID string
	model   string
	at      time.Time
	input   int
	output  int
}

func piSessionPath(name string) string {
	return filepath.Join(sessions.PiDir(), "sessions", "--work--", name+".jsonl")
}

func writePiCall(t *testing.T, path, sessionID, model string, at time.Time, input, output int) {
	t.Helper()
	writePiCalls(t, path, sessionID, piCallSpec{
		entryID: "e-" + sessionID,
		model:   model,
		at:      at,
		input:   input,
		output:  output,
	})
}

func writePiCalls(t *testing.T, path, sessionID string, calls ...piCallSpec) {
	t.Helper()
	if len(calls) == 0 {
		t.Fatal("writePiCalls: no calls")
	}
	lines := []any{
		map[string]any{
			"type":      "session",
			"version":   3,
			"id":        sessionID,
			"timestamp": calls[0].at.Add(-time.Minute).Format(time.RFC3339Nano),
			"cwd":       "/work/pi",
		},
	}
	for i, c := range calls {
		eid := c.entryID
		if eid == "" {
			eid = fmt.Sprintf("e-%s-%d", sessionID, i)
		}
		lines = append(lines, map[string]any{
			"type":      "message",
			"id":        eid,
			"parentId":  nil,
			"timestamp": c.at.Format(time.RFC3339Nano),
			"message": map[string]any{
				"role":       "assistant",
				"content":    []any{},
				"provider":   "openai",
				"model":      c.model,
				"stopReason": "stop",
				"usage": map[string]int{
					"input":       c.input,
					"output":      c.output,
					"cacheRead":   0,
					"cacheWrite":  0,
					"totalTokens": c.input + c.output,
				},
			},
		})
	}
	var data []byte
	for _, line := range lines {
		b, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, b...), '\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
