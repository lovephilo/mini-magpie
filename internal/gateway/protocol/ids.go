package protocol

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

const (
	// AnthropicIDMark prefixes base64url-encoded or salted Anthropic tool IDs.
	AnthropicIDMark = "mp_"
	// InterruptedTool is the synthetic error content injected for unanswered tool calls.
	InterruptedTool = "[The result of this tool call is unavailable: the turn was interrupted.]"
	// SkipSignature is Gemini's sentinel thought signature bypassing validation on unsigned history.
	SkipSignature = "skip_thought_signature_validator"
)

// SafeIDChars matches safe Anthropic/Responses tool and item ID characters.
var SafeIDChars = lazyre.New(`^[A-Za-z0-9_-]+$`)

// idSeq keeps IDs generated within a single clock tick distinct (Windows'
// clock can stay on one tick for up to 15.6 ms).
var idSeq atomic.Uint32

var idClockSlot hook.Slot[func() time.Time]

// SetIDClock overrides the clock used by NewID (for tests) and returns a
// restore closure.
func SetIDClock(fn func() time.Time) func() {
	return idClockSlot.Set(fn)
}

// NewID generates a unique monotonic hex identifier.
func NewID() string {
	now := time.Now
	if fn, ok := idClockSlot.Get(); ok && fn != nil {
		now = fn
	}
	return fmt.Sprintf("%x%08x", now().UnixNano(), idSeq.Add(1))
}
