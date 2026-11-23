package gateway

import (
	"fmt"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/usage"
)

// anthCacheStart reports the writes billed for one Anthropic round.
func anthCacheStart(writes int, split bool) string {
	usage := fmt.Sprintf(`"cache_creation_input_tokens":%d`, writes)
	if split {
		usage += fmt.Sprintf(`,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":0}`, writes)
	}
	return `{"type":"message_start","message":{"id":"m1","type":"message","role":"assistant","model":"m","content":[],"usage":{` + usage + `}}}`
}

func TestStreamCutZeroCacheSplitKeepsWrites(t *testing.T) {
	f := &cutAnthropic{
		cuts: map[int][]string{0: {anthCacheStart(30, false), anthText("hel")}},
		whole: []string{
			anthCacheStart(20, true), anthText("lo"),
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4,"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}}}`,
			`{"type":"message_stop"}`,
		},
	}
	body := continuationChatServer(t, "m", f)
	if f.calls() != 2 {
		t.Fatalf("calls = %d, want 2", f.calls())
	}
	if prefill, ok := f.lastAssistantText(t, 1); !ok || prefill != "hel" {
		t.Fatalf("second try did not continue the cut reply: %q, %v", prefill, ok)
	}
	if got := chatTextOf(body); got != "hello" {
		t.Fatalf("client's text = %q, want hello", got)
	}
	u := chatUsageOf(body)
	details, _ := u["prompt_tokens_details"].(map[string]any)
	// told the continuation's writes, billed both tries'
	if got := details["cache_write_tokens"]; got != 20.0 {
		t.Fatalf("zero delta after cut try reduced client cache writes: got %v, want the last try's 20; usage %v", got, u)
	}
	if r := usage.Load(time.Time{}); len(r) != 1 || r[0].CacheWrite != 50 {
		t.Fatalf("ledger %+v, want both tries' writes billed: 50", r)
	}
}
