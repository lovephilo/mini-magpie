package protocol

import (
	"encoding/base64"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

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

// AnthropicOutID encodes a tool call ID into Anthropic's [A-Za-z0-9_-]+
// character set while passing already-safe IDs through unchanged.
func AnthropicOutID(id string) string {
	if id == "" {
		return id
	}
	return SafeCallID(AnthropicIDMark, id)
}

// AnthropicInID decodes an AnthropicOutID-encoded tool call ID back to the
// upstream's original ID, leaving salted relay IDs untouched.
func AnthropicInID(id string) string {
	if _, salted := UnsaltCallID(id); salted {
		return id
	}
	return RawCallID(AnthropicIDMark, id)
}

// SafeCallID encodes id into [A-Za-z0-9_-]+ with mark prefix when needed.
func SafeCallID(mark, id string) string {
	if SafeIDChars.MatchString(id) && !strings.HasPrefix(id, mark) {
		return id
	}
	return mark + base64.RawURLEncoding.EncodeToString([]byte(id))
}

// RawCallID reverses SafeCallID, returning id unchanged if SafeCallID did not
// produce it.
func RawCallID(mark, id string) string {
	if !strings.HasPrefix(id, mark) || !SafeIDChars.MatchString(id) {
		return id
	}
	raw, err := base64.RawURLEncoding.DecodeString(id[len(mark):])
	if err != nil || len(raw) == 0 || !utf8.Valid(raw) || SafeCallID(mark, string(raw)) != id {
		return id
	}
	return string(raw)
}
