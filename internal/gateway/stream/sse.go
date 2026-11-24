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

// EventEnd returns the byte index where the first whole SSE event in b ends,
// or -1 if b does not yet contain a complete event boundary (\n\n or \n\r\n).
func EventEnd(b []byte) int {
	for i := 0; i+1 < len(b); i++ {
		if b[i] != '\n' {
			continue
		}
		if b[i+1] == '\n' {
			return i + 2
		}
		if b[i+1] == '\r' && i+2 < len(b) && b[i+2] == '\n' {
			return i + 3
		}
	}
	return -1
}

// TidyEvents passes each complete SSE event in buf through event, returning
// the rewritten output and the remaining incomplete trailing bytes moved to
// the front of buf so subsequent writes can append into the same backing slice.
func TidyEvents(buf []byte, event func(ev []byte) []byte) (out, rest []byte) {
	at := 0
	for {
		n := EventEnd(buf[at:])
		if n < 0 {
			break
		}
		if out == nil {
			out = make([]byte, 0, len(buf))
		}
		out = append(out, event(buf[at:at+n])...)
		at += n
	}
	return out, append(buf[:0], buf[at:]...)
}

// EventData returns an SSE event's data payload joined across data lines.
// Single-line events return a zero-copy subslice of ev.
func EventData(ev []byte) []byte {
	var data, first []byte
	n := 0
	for rest := ev; len(rest) > 0; {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		d, ok := bytes.CutPrefix(bytes.TrimRight(line, "\r"), []byte("data:"))
		if !ok {
			continue
		}
		d = bytes.TrimPrefix(d, []byte(" "))
		switch n {
		case 0:
			first = d
		case 1:
			data = append(append(append([]byte(nil), first...), '\n'), d...)
		default:
			data = append(append(data, '\n'), d...)
		}
		n++
	}
	if n == 1 {
		return first
	}
	return data
}

// WithData replaces ev's data lines with a single data line carrying data.
func WithData(ev, data []byte) []byte {
	var out []byte
	put := false
	for _, line := range bytes.SplitAfter(ev, []byte("\n")) {
		body := bytes.TrimRight(line, "\r\n")
		if bytes.HasPrefix(body, []byte("data:")) {
			if !put {
				out = append(append(append(out, "data: "...), data...), line[len(body):]...)
				put = true
			}
			continue
		}
		out = append(out, line...)
	}
	return out
}
