package observability

import (
	"sync"
	"time"
)

// tokenRates learns how many output tokens a provider's model writes per
// content byte, from streamed replies whose vendor said their output
// tokens, to estimate a reply in flight before its usage comes (#4951).
// An estimate is never learned from, and under liveRateMin replies there
// is none: the page then shows no tokens rather than a guess.
//
// The rates are kept in memory only: a restart learns them again in
// liveRateMin replies, and nothing is written per request.
const (
	LiveRateMin  = 3   // replies learned before a pair estimates
	LiveRateKeys = 256 // pairs kept, the least recently learned dropped
)

// RateSample is a pair's sums: estimating a ratio needs no more.
type RateSample struct {
	Bytes, Output int64
	Seen          int
	At            int64
}

type TokenRates struct {
	mu sync.Mutex
	m  map[string]RateSample
}

// LiveRates is the gateway's one: Estimate runs on every write of a
// stream, a multiplication under a lock nothing blocks under.
var LiveRates = &TokenRates{m: map[string]RateSample{}}

func rateKey(provider, model string) string {
	if provider == "" || model == "" {
		return ""
	}
	return provider + "/" + model
}

// Estimate is content's output tokens at the pair's learned rate, rounded
// down, or 0 when it has none yet.
func (t *TokenRates) Estimate(provider, model string, content int64) int {
	if content <= 0 || provider == "" || model == "" {
		return 0
	}
	t.mu.Lock()
	s, ok := t.m[rateKey(provider, model)]
	t.mu.Unlock()
	if !ok || s.Seen < LiveRateMin || s.Bytes <= 0 || s.Output <= 0 {
		return 0
	}
	// in floats: the sums grow with every reply, and their product with a
	// long reply's content would overflow
	return int(float64(content) * float64(s.Output) / float64(s.Bytes))
}

// Learn adds one finished reply: content bytes and the vendor's output.
func (t *TokenRates) Learn(provider, model string, content int64, output int) {
	key := rateKey(provider, model)
	if key == "" || content <= 0 || output <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]RateSample{}
	}
	s := t.m[key]
	s.Bytes += content
	s.Output += int64(output)
	s.Seen++
	s.At = time.Now().UnixNano()
	t.m[key] = s
	if len(t.m) > LiveRateKeys {
		oldest, at := "", int64(1<<62)
		for k, v := range t.m {
			if v.At < at {
				oldest, at = k, v.At
			}
		}
		delete(t.m, oldest)
	}
}

// ResetRates forgets every rate, for a test.
func ResetRates() {
	LiveRates.mu.Lock()
	LiveRates.m = map[string]RateSample{}
	LiveRates.mu.Unlock()
}

// Rate is the pair's learned output tokens a content byte, false when it
// has none yet (as Estimate).
func (t *TokenRates) Rate(provider, model string) (float64, bool) {
	if provider == "" || model == "" {
		return 0, false
	}
	t.mu.Lock()
	s, ok := t.m[rateKey(provider, model)]
	t.mu.Unlock()
	if !ok || s.Seen < LiveRateMin || s.Bytes <= 0 || s.Output <= 0 {
		return 0, false
	}
	return float64(s.Output) / float64(s.Bytes), true
}

// Sample returns the recorded sample for provider/model, if any.
func (t *TokenRates) Sample(provider, model string) (RateSample, bool) {
	t.mu.Lock()
	s, ok := t.m[rateKey(provider, model)]
	t.mu.Unlock()
	return s, ok
}
