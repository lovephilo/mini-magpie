package gateway

import (
	"bytes"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/redact"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Recent-call bodies are diagnostics, not an unbounded traffic log. Keeping the
// first 256 KiB is enough to inspect ordinary prompts and responses while
// preventing images or long streams from multiplying into tens of MiB across
// 40 calls.
const callBodyLimit = 256 << 10

// wholeBodyLimit asks a spool for every byte it is given, for a body the OTLP
// export wants uncut (#538).
const wholeBodyLimit = -1

type capturedBody struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *capturedBody) add(p []byte) {
	if c.buf.Len() >= callBodyLimit {
		c.truncated = c.truncated || len(p) > 0
		return
	}
	n := min(len(p), callBodyLimit-c.buf.Len())
	_, _ = c.buf.Write(p[:n])
	if n < len(p) {
		c.truncated = true
	}
}

func (c *capturedBody) text() string { return c.buf.String() }

// captureRequestBody is a request's first callBodyLimit bytes, copied once:
// through a capturedBody it was copied into a buffer and then again into
// its string, 512 KiB for every request of 256 KiB or more.
func captureRequestBody(p []byte) (string, bool) {
	return string(p[:min(len(p), callBodyLimit)]), len(p) > callBodyLimit
}

type captureResponseWriter struct {
	http.ResponseWriter
	body capturedBody
	// full: the whole body, for the request archive, when it is on
	full *spool
	// whole: the whole body, for an observer that asks for it uncut (#538)
	whole *spool
	// tools: whether the reply calls a tool, for a turn's end (turns)
	tools *toolScan
	// live: the reply counted for the Routing page while it is out
	// (live.go), nil when it isn't
	live *liveRow
}

func (w *captureResponseWriter) Write(p []byte) (int, error) {
	w.live.Observe(p)
	w.body.add(p)
	w.tools.Add(p)
	if w.full != nil {
		w.full.Add(p)
	}
	if w.whole != nil {
		w.whole.Add(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *captureResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// withBodies hands a call's captured request and reply to its usage
// record while an observer wants them (the OTLP export's bodies, #538) —
// their secrets scrubbed as the request archive's are, on top of the
// placeholders Mask secrets puts in — and leaves the record without them
// otherwise. A call captured whole (usage.WholeBodies) carries them in
// wholeIn/wholeOut; otherwise the first 256 KiB Recent calls keeps is what
// goes.
func withBodies(rec *usage.Record, c *Call) {
	if usage.ObservedBodies() == usage.NoBodies {
		return
	}
	in, inCut := c.RequestBody, c.RequestTruncated
	if c.wholeIn != nil {
		in, inCut = string(c.wholeIn), c.wholeInCut
	}
	if c.maskIn != nil {
		if m := c.maskIn.body(); c.wholeIn != nil {
			in = string(m)
		} else {
			in, inCut = captureRequestBody(m)
		}
	}
	out, outCut := c.ResponseBody, c.ResponseTruncated
	if c.wholeOut != nil {
		out, outCut = string(c.wholeOut), c.wholeOutCut
	}
	rec.BodyIn = bodyForExport(in, inCut)
	rec.BodyOut = bodyForExport(out, outCut)
}

func bodyForExport(body string, cut bool) string {
	if body == "" {
		return ""
	}
	body = string(redact.ScrubJSON([]byte(body)))
	if cut {
		body += usage.BodyCut
	}
	return body
}
