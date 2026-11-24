package stream

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestSSEFrameHelpers(t *testing.T) {
	raw := []byte("event: msg\ndata: {\"a\":1}\n\nevent: next\r\ndata: line1\r\ndata: line2\r\n\r\npartial")
	if end := EventEnd(raw); end != len("event: msg\ndata: {\"a\":1}\n\n") {
		t.Fatalf("EventEnd = %d", end)
	}
	var seen [][]byte
	out, rest := TidyEvents(append([]byte(nil), raw...), func(ev []byte) []byte {
		data := EventData(ev)
		seen = append(seen, append([]byte(nil), data...))
		return WithData(ev, bytes.ToUpper(data))
	})
	if len(seen) != 2 || string(seen[0]) != `{"a":1}` || string(seen[1]) != "line1\nline2" {
		t.Fatalf("seen = %q", seen)
	}
	if string(rest) != "partial" {
		t.Fatalf("rest = %q", rest)
	}
	if !bytes.Contains(out, []byte(`data: {"A":1}`)) || !bytes.Contains(out, []byte("data: LINE1\nLINE2\r\n\r\n")) {
		t.Fatalf("rewritten output unexpected: %q", out)
	}
}

func TestFirstTokenTracksStreamAndSkipsJSON(t *testing.T) {
	f := FirstToken{Start: time.Now().Add(-200 * time.Millisecond)}
	var gotOnFirst int64
	f.OnFirst = func(ms int64) { gotOnFirst = ms }
	streamBytes := "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"think\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"
	for i := 0; i < len(streamBytes); i += 11 {
		f.See([]byte(streamBytes[i:min(i+11, len(streamBytes))]))
	}
	ttft, text := f.Ms()
	if ttft < 100 || text < ttft || gotOnFirst != ttft || f.Off() || f.HasPending() {
		t.Fatalf("unexpected timing: ttft=%d text=%d onFirst=%d off=%v pend=%v", ttft, text, gotOnFirst, f.Off(), f.HasPending())
	}
	if !f.HidesReasoning(provider.Chat, 0) {
		t.Fatal("expected HidesReasoning when reasoning streamed with zero counted tokens")
	}

	j := FirstToken{Start: time.Now()}
	j.See([]byte(`{"choices":[{"message":{"content":"hi"}}]}`))
	if !j.Off() {
		t.Fatal("expected JSON reply to turn off FirstToken")
	}
}

func TestLoopGuardDetectsCycleAndRunOn(t *testing.T) {
	chatEv := func(field, s string) []byte {
		b, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"delta": map[string]any{field: s}}},
		})
		return append(append([]byte("data: "), b...), "\n\n"...)
	}

	var g LoopGuard
	var tripped bool
	for i := 0; i < LoopWindow+10; i++ {
		if trip, ok := g.Feed(chatEv("reasoning_content", "Now.\nWriting.\n")); ok {
			if !trip.Reasoning || !strings.Contains(trip.Message(), LoopGuardSaid) {
				t.Fatalf("unexpected trip: %+v", trip)
			}
			tripped = true
			break
		}
	}
	if !tripped || g.Spoke() {
		t.Fatalf("tripped=%v spoke=%v", tripped, g.Spoke())
	}

	var g2 LoopGuard
	trip, ok := g2.Feed(chatEv("content", strings.Repeat("mcp ", 2500)))
	if !ok || trip.Reasoning || !trip.RunOn || !g2.Spoke() {
		t.Fatalf("run-on trip failed: ok=%v trip=%+v spoke=%v", ok, trip, g2.Spoke())
	}
}
