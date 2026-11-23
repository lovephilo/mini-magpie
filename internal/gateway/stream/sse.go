// Package stream provides SSE framing/parsing, bare upstream error framing,
// HTTP/2 request-body stall guarding, per-try network timing traces, and
// protocol-aware in-flight content byte counting.
package stream

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// ReadSSE walks a server-sent event stream, calling fn with each event's
// name and data. Data lines of one event are joined with newlines.
func ReadSSE(r io.Reader, fn func(event, data string) error) error {
	return ReadSSEAlive(r, fn, nil)
}

// ReadSSEAlive is ReadSSE that also calls alive, when not nil, after each
// event and each comment: every sign that the stream is alive, a
// keepalive (": keepalive") as much as an answer. An error the upstream
// wrote as a JSON line of its own is read as the data event it means
// (BareErrors).
func ReadSSEAlive(r io.Reader, fn func(event, data string) error, alive func()) error {
	if _, ok := r.(*bareErrorReader); !ok {
		r = BareErrors(r)
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 32<<20)
	var event string
	var data []string
	flush := func() error {
		if len(data) == 0 {
			event = ""
			return nil
		}
		err := fn(event, strings.Join(data, "\n"))
		event, data = "", nil
		if err == nil && alive != nil {
			alive()
		}
		return err
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if err := flush(); err != nil {
				return err
			}
		case strings.HasPrefix(line, ":"):
			if alive != nil {
				alive()
			}
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(line[6:])
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(line[5:], " "))
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return sc.Err()
}

// CommentOnly reports whether p holds SSE comment lines and blank lines
// only, at least one comment: the gateway's keepalive. It allocates
// nothing, as it runs on every write.
func CommentOnly(p []byte) bool {
	saw, start := false, true
	for _, c := range p {
		switch {
		case c == '\n':
			start = true
		case c == '\r' && start:
		case start:
			if c != ':' {
				return false
			}
			saw, start = true, false
		}
	}
	return saw
}

// Writer writes SSE events to a client and flushes each one.
type Writer struct {
	w     http.ResponseWriter
	f     http.Flusher
	begun bool
	wrote time.Time // when the client was last written to
}

// NewWriter creates an SSE writer backed by w.
func NewWriter(w http.ResponseWriter) *Writer {
	f, _ := w.(http.Flusher)
	return &Writer{w: w, f: f}
}

// NewBegunWriter creates an SSE writer whose 200 status and SSE headers have
// already been written (for example by an earlier keepalive flush).
func NewBegunWriter(w http.ResponseWriter) *Writer {
	sw := NewWriter(w)
	sw.begun = true
	return sw
}

// Begin sends SSE response headers and HTTP 200 if not already begun.
func (s *Writer) Begin() {
	if s.begun {
		return
	}
	s.begun = true
	h := s.w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	if h.Get("Connection") == "" { // a handed-off gateway's close stays (closesWhenHandedOff)
		h.Set("Connection", "keep-alive")
	}
	h.Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	s.Flush()
	s.wrote = time.Now()
}

// Flush flushes the underlying ResponseWriter if it implements http.Flusher.
func (s *Writer) Flush() {
	if s.f != nil {
		s.f.Flush()
	}
}

// Quiet is how long the client has had nothing from s; a stream not yet
// begun has been quiet for ever.
func (s *Writer) Quiet() time.Duration {
	if !s.begun {
		return 1<<63 - 1
	}
	return time.Since(s.wrote)
}

// Comment writes an SSE comment, which every event stream reader skips:
// no event, only the news that the stream is alive. No blank line after
// it: openai-go v2 (Crush) reads a blank line as an event even with no
// data, and fails on it ("unexpected end of JSON input").
func (s *Writer) Comment(text string) {
	s.Begin()
	io.WriteString(s.w, ": "+text+"\n")
	s.Flush()
	s.wrote = time.Now()
}

// Event writes one event; a JSON-marshallable value or a raw string.
func (s *Writer) Event(name string, v any) {
	s.Begin()
	var b bytes.Buffer
	if name != "" {
		b.WriteString("event: ")
		b.WriteString(name)
		b.WriteByte('\n')
	}
	b.WriteString("data: ")
	switch x := v.(type) {
	case string:
		b.WriteString(x)
	case []byte:
		b.Write(x)
	case json.RawMessage:
		b.Write(x)
	default:
		j, _ := json.Marshal(x)
		b.Write(j)
	}
	b.WriteString("\n\n")
	s.w.Write(b.Bytes())
	s.Flush()
	s.wrote = time.Now()
}
