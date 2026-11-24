package observability

import (
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/stream"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// LiveRow counts a reply as the gateway writes it to the agent, for the
// Routing page to show while it is out (#4951, Canda15): how many bytes
// the agent has had, when the model last wrote content, and what that
// content is worth in output tokens. A reply mid-reasoning or a long one
// otherwise looks stuck. It counts and drops: no byte is kept or changed.
//
// captureResponseWriter.Write, which every byte to the agent passes,
// calls Observe; it may be called from a held stream's keepalive and the
// try's goroutine in turn, so everything is under mu, which nothing that
// blocks is called under.
type LiveRow struct {
	mu sync.Mutex
	// bytes is every byte written to the agent, SSE framing and the
	// gateway's own keepalive comments included
	bytes int64
	// contentAt is the epoch ms of the last write that was not only SSE
	// comments: a keepalive never moves it, so a stuck reply shows still
	contentAt int64
	// provider and model are the try's that answers (Routed), whose
	// learned rate estimates the tokens
	provider, model string
	counter         stream.ContentCounter
	ended           bool
	agent, session  string
	curves          *CurveMeter
	onUpdate        func(bytes, contentAt int64, estimatedTokens int)
}

// NewLiveRow starts counting a reply written to an agent on protocol from.
// curves and onUpdate may be nil.
func NewLiveRow(agent, session, model string, from provider.Protocol, curves *CurveMeter, onUpdate func(bytes, contentAt int64, estimatedTokens int)) *LiveRow {
	return &LiveRow{
		agent:    agent,
		session:  session,
		model:    model,
		counter:  stream.NewContentCounter(from),
		curves:   curves,
		onUpdate: onUpdate,
	}
}

// Observe counts one write to the agent and notifies its route callback.
func (l *LiveRow) Observe(p []byte) {
	if l == nil || len(p) == 0 {
		return
	}
	l.mu.Lock()
	l.bytes += int64(len(p))
	if !stream.CommentOnly(p) {
		l.contentAt = time.Now().UnixMilli()
	}
	was := l.counter.Total()
	l.counter.Add(p)
	bytes, contentAt, content := l.bytes, l.contentAt, l.counter.Total()
	prov, model := l.provider, l.model
	l.mu.Unlock()
	l.curves.Add(l.agent, l.session, prov, model, content-was)
	l.tell(bytes, contentAt, prov, model, content)
}

func (l *LiveRow) tell(bytes, contentAt int64, prov, model string, content int64) {
	if l.onUpdate == nil {
		return
	}
	l.onUpdate(bytes, contentAt, LiveRates.Estimate(prov, model, content))
}

// Totals returns the row's bytes, content bytes and last content time.
func (l *LiveRow) Totals() (bytes, content, contentAt int64) {
	if l == nil {
		return 0, 0, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.bytes, l.counter.Total(), l.contentAt
}

// IsSSE reports whether the observed reply is being parsed as an SSE stream.
func (l *LiveRow) IsSSE() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.counter.IsSSE()
}

// Routed names the provider and model of the try about to answer: after a
// fallback it is another than the first.
func (l *LiveRow) Routed(prov, model string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.provider = prov
	if model != "" {
		l.model = model
	}
	l.mu.Unlock()
}

// Finish ends the count once: the last event still in the buffer is
// counted, and a streamed reply that did not fail and whose vendor said
// its output tokens is learned from. An agent that went away after the
// last content still makes a sample, the usage in hand saying the vendor
// finished the reply.
func (l *LiveRow) Finish(failed bool, output int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	if l.ended {
		l.mu.Unlock()
		return
	}
	l.ended = true
	l.counter.Flush()
	sse, content := l.counter.IsSSE(), l.counter.Total()
	bytes, contentAt, prov, model := l.bytes, l.contentAt, l.provider, l.model
	l.mu.Unlock()
	if sse && !failed && output > 0 {
		LiveRates.Learn(prov, model, content, output)
	}
	l.tell(bytes, contentAt, prov, model, content)
}
