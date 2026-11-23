package gateway

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Both streaming and buffered replies must report a failure when the
// provider closes its event stream before sending a stop or an error.
func TestRelayUnendedReplyFails(t *testing.T) {
	for _, said := range []string{"", "half an ans"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("said=%q/stream=%v", said, stream), func(t *testing.T) {
				events := make(chan Event, 4)
				events <- Event{Kind: KStart, Model: "m"}
				if said != "" {
					events <- Event{Kind: KText, Text: said}
				}
				close(events)
				rec := httptest.NewRecorder()
				r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
				var u Usage
				aborted := false
				code, msg := relay(rec, r, provider.Chat, "Test provider", &Request{Model: "m", Stream: stream}, events, &u,
					func() { aborted = true })
				if msg == "" {
					t.Fatalf("status %d, expected a failed reply:\n%s", code, rec.Body.String())
				}
				if stream {
					if !strings.Contains(rec.Body.String(), `"error":{`) || strings.Contains(rec.Body.String(), "[DONE]") {
						t.Fatalf("a stream finished as a reply:\n%s", rec.Body.String())
					}
					return
				}
				if code != 502 || !aborted || strings.Contains(rec.Body.String(), `"choices"`) {
					t.Fatalf("status %d, aborted %v:\n%s", code, aborted, rec.Body.String())
				}
			})
		}
	}
}
