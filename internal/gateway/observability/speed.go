package observability

import (
	"math"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Speed lately, for Speed first (routes.Fastest): of each account or key
// and model (restID), a decayed average of its streamed answers' time to
// first token and of how fast they wrote. Kept in memory, a few numbers
// each, written once as an answer ends (noteSpeed) and read with a map
// lookup per candidate as a pool routed by speed is weighed: the usage
// history is never read for it. A restart forgets them, and each is
// measured again as Fastest's probes give it a turn.

// speedHalfLife: a sample counts half after this, against those since.
// speedStale: this long after its last answer a seat counts as not
// measured lately, and Fastest gives it a turn now and then to be
// measured again, so one that was slow once isn't kept last for good.
const (
	SpeedHalfLife = 20 * time.Minute
	SpeedStale    = time.Hour
)

// speedMost bounds the records: past it, those not measured lately go.
const speedMost = 4096

type SpeedRec struct {
	TTFT, TTFTW float64   // the average ms to the first token, and its samples' weight
	TPS, TPSW   float64   // the average output tokens a second, and its samples' weight
	At, TPSAt   time.Time // the last sample of each
}

// TrySpeed carries the timing fields of a finished try needed by NoteTrySpeed.
type TrySpeed struct {
	ReasoningHidden bool
	Millis          int64
	TTFT            int64
	FirstText       int64
	Flow            int64
	FirstReasoning  int64
}

var speeds = struct {
	sync.Mutex
	m map[string]SpeedRec // candidate restID → its speed lately
}{m: map[string]SpeedRec{}}

func decayed(w float64, since time.Duration) float64 {
	if since <= 0 {
		return w
	}
	return w * math.Exp2(-since.Seconds()/SpeedHalfLife.Seconds())
}

// fold is avg of weight w, decayed by since, with x added at weight 1.
func fold(avg, w float64, since time.Duration, x float64) (float64, float64) {
	w = decayed(w, since)
	return (avg*w + x) / (w + 1), w + 1
}

// NoteSpeed records an answer of restID's: ttft ms from its try's start to
// its first content, and, when its pace was told, tokens written in w ms
// after it (usage.DecodeOf). A reply that wasn't streamed has no ttft and
// tells nothing.
func NoteSpeed(restID string, ttft int64, tokens int, w int64, now time.Time) {
	if ttft <= 0 {
		return
	}
	speeds.Lock()
	defer speeds.Unlock()
	r := speeds.m[restID]
	r.TTFT, r.TTFTW = fold(r.TTFT, r.TTFTW, now.Sub(r.At), float64(ttft))
	r.At = now
	if tokens > 0 && w > 0 {
		r.TPS, r.TPSW = fold(r.TPS, r.TPSW, now.Sub(r.TPSAt), float64(tokens)*1000/float64(w))
		r.TPSAt = now
	}
	if _, had := speeds.m[restID]; !had && len(speeds.m) >= speedMost {
		for k, o := range speeds.m {
			if now.Sub(o.At) > SpeedStale {
				delete(speeds.m, k)
			}
		}
	}
	speeds.m[restID] = r
}

// NoteTrySpeed is NoteSpeed of a try that answered, its pace as
// usage.DecodeOf counts it for the Requests and Usage pages.
func NoteTrySpeed(restID string, t TrySpeed, out, reasoning int, now time.Time) {
	tokens, w := 0, int64(0)
	if !t.ReasoningHidden || t.FirstText > 0 || t.FirstReasoning > 0 {
		tokens, w = usage.DecodeOf(out, reasoning, t.Millis, t.TTFT, t.FirstText, t.Flow, t.FirstReasoning)
	}
	NoteSpeed(restID, t.TTFT, tokens, w, now)
}

// SpeedOf is restID's speed lately: its average ms to the first token and
// tokens a second, 0 for what wasn't measured lately.
func SpeedOf(restID string, now time.Time) (ttft, tps float64) {
	speeds.Lock()
	r, ok := speeds.m[restID]
	speeds.Unlock()
	if !ok {
		return 0, 0
	}
	if now.Sub(r.At) > SpeedStale {
		return 0, 0
	}
	if !r.TPSAt.IsZero() && now.Sub(r.TPSAt) <= SpeedStale {
		tps = r.TPS
	}
	return r.TTFT, tps
}

// ForgetSpeeds drops every speed: a test starts anew.
func ForgetSpeeds() {
	speeds.Lock()
	speeds.m = map[string]SpeedRec{}
	speeds.Unlock()
}

// SpeedSnapshot returns a shallow copy of recorded speeds, for tests.
func SpeedSnapshot() map[string]SpeedRec {
	speeds.Lock()
	defer speeds.Unlock()
	out := make(map[string]SpeedRec, len(speeds.m))
	for k, v := range speeds.m {
		out[k] = v
	}
	return out
}

// SeedSpeed sets a recorded speed entry directly, for tests.
func SeedSpeed(restID string, rec SpeedRec) {
	speeds.Lock()
	speeds.m[restID] = rec
	speeds.Unlock()
}
