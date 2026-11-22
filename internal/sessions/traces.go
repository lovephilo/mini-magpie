package sessions

// Agent trace readers are separate from the usage/listing cache: they retain
// just an incremental cursor and the active interaction, never session titles
// or completed conversations. They don't send data themselves.
import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// TraceSpan is a recorded agent operation, model response, or tool execution.
type TraceSpan struct {
	Agent, Session, Turn, ID, Parent, Name, Kind, Model, Provider, Served string
	Start, End                                                            time.Time
	Input, Output                                                         string
	Tokens                                                                Tokens
	Reasoning                                                             int
	Error, Inferred                                                       bool
	Update                                                                bool
	Pending                                                               bool // ancestry only; export the root when the interaction finishes
}

type traceTurn struct {
	id                string
	start, last       time.Time
	input, output     string
	failed, completed bool
	finishAfter       time.Time
}

// Allow a timing extension to append its final event across reader polls.
// Plain Pi still finishes on the next regular (two-second) poll.
const piTimingGrace = time.Second

type traceCursor struct {
	info           os.FileInfo
	offset         int64
	size           int64
	mod            time.Time
	agent, session string
	turns          map[string]*traceTurn
	current        string
	tools          map[string]TraceSpan
	parents        map[string]string
}

// TraceReader follows supported local agent stores modified since activation.
// Existing lines establish ancestry, but events older than Since aren't emitted.
// Deterministic IDs make resumed rollouts and copied session branches idempotent.
type TraceReader struct {
	visible    []TraceSession
	identities *TraceSessionIndex
	Since      time.Time
	files      map[string]*traceCursor
}

func NewTraceReader(since time.Time) *TraceReader {
	return &TraceReader{Since: since, identities: new(TraceSessionIndex), files: map[string]*traceCursor{}}
}

// TraceAgent lists formats with an interaction and tool-aware trace adapter.
func TraceAgent(agent string) bool {
	return agent == "pi"
}

func traceLineFiles() []file {
	return allowed(slices.Clone(piFiles()))
}

func TraceID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}
func traceSpanID(parts ...string) string { return TraceID(parts...)[:16] }
func (c *traceCursor) span(turn, id, name, kind string, start, end time.Time) TraceSpan {
	return TraceSpan{Agent: c.agent, Session: c.session, Turn: turn, ID: traceSpanID(c.agent, c.session, turn, id), Parent: traceSpanID(c.agent, c.session, turn, "root"), Name: name, Kind: kind, Start: start, End: end}
}
func (c *traceCursor) root(t *traceTurn, end time.Time, failed bool) TraceSpan {
	s := c.span(t.id, "root", c.agent+" interaction", "span", t.start, end)
	s.Parent = ""
	s.Input = t.input
	s.Output = t.output
	s.Error = failed
	return s
}
func (c *traceCursor) turn(id string, at time.Time) *traceTurn {
	t := c.turns[id]
	if t == nil {
		if len(c.turns) >= 32 {
			var oldest string
			var at time.Time
			for key, turn := range c.turns {
				if oldest == "" || turn.last.Before(at) {
					oldest, at = key, turn.last
				}
			}
			delete(c.turns, oldest)
		}
		t = &traceTurn{id: id, start: at, last: at}
		c.turns[id] = t
	}
	return t
}

// Poll reads appended complete lines only. It limits watched files to the most
// recent sessions; a partial last line remains for the following poll.
func (r *TraceReader) Poll(bodies bool) []TraceSpan {
	files := traceRecentFiles(traceLineFiles())
	r.visible = r.identities.poll(files)
	var result []TraceSpan
	budget := int64(8 << 20)
	seen := map[string]bool{}
	var long []byte // nextTraceLine's buffer for a line longer than its reader's
	for _, f := range files {
		seen[f.path] = true
		// Filesystem timestamps can be coarse or lag the write (Linux VFS).
		// Use mtime only to prune clearly old stores; event timestamps below
		// still enforce the exact activation boundary and prevent history replay.
		if budget <= 0 || f.mod.Before(modOf(r.Since.Add(-2*time.Second))) {
			continue
		}
		c := r.files[f.path]
		if c == nil || f.size < c.offset {
			c = newTraceCursor(f)
			r.files[f.path] = c
		}
		if c.size == f.size && c.mod.Equal(f.mod.Time()) {
			for _, s := range c.finishPi(time.Now()) {
				if !s.End.Before(r.Since) {
					result = append(result, s)
				}
			}
			continue
		}
		h, err := os.Open(f.path)
		if err != nil {
			continue
		}
		info, err := h.Stat()
		if err != nil {
			h.Close()
			continue
		}
		if c.info != nil && !os.SameFile(c.info, info) {
			c = newTraceCursor(f)
			r.files[f.path] = c
		}
		c.info = info
		if _, err = h.Seek(c.offset, io.SeekStart); err != nil {
			h.Close()
			continue
		}
		b, release := lineReader(h, scanBuffer(h, c.offset))
		// A large file is processed in bounded slices so one session cannot monopolize polling.
		read := int64(0)
		for read < budget {
			var line []byte
			line, long, err = nextTraceLine(b, h, c.offset, long)
			if err != nil {
				break
			}
			c.offset += int64(len(line))
			read += int64(len(line))
			spans := c.pi(line, bodies)
			for _, s := range spans {
				if !s.End.Before(r.Since) && !s.Start.IsZero() && !s.End.Before(s.Start) && s.Session != "" {
					result = append(result, s)
				}
			}
		}
		release()
		h.Close()
		budget -= read
		if c.offset == f.size {
			// Prefer timing-final, allowing a bounded wait across polls when
			// the extension has not appended it yet.
			for _, s := range c.finishPi(time.Now()) {
				if !s.End.Before(r.Since) {
					result = append(result, s)
				}
			}
			c.size, c.mod = f.size, f.mod.Time()
		}
	}
	for path := range r.files {
		if !seen[path] {
			delete(r.files, path)
		}
	}
	return result
}

// nextTraceLine is the next line of f, at off, read through b: the line with
// its newline, as b.ReadBytes would give it, or an error when it has no
// end yet (read again once it has). A line b's buffer holds is handed over
// in it, good until the next read of b. A longer one (a pasted image in a
// Codex rollout) is gathered into long, made once at the line's own length
// read ahead in f, and long is given back to be used for the next one.
// Through ReadBytes every line was a copy of its own, and a long one cost
// about twice its size, gathered in 4 KiB pieces and then copied whole.
func nextTraceLine(b *bufio.Reader, f *os.File, off int64, long []byte) (line, kept []byte, err error) {
	long = long[:0]
	for {
		chunk, err := b.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			if len(long) == 0 {
				l := lineLen(f, off, math.MaxInt)
				if l == 0 {
					return nil, long, io.ErrUnexpectedEOF // no end yet
				}
				if l > cap(long) {
					long = make([]byte, 0, l)
				}
			}
			// a file rewritten since the read ahead only grows long again
			long = append(long, chunk...)
			continue
		}
		if err != nil {
			return nil, long, err
		}
		if len(long) == 0 {
			return chunk, long, nil
		}
		long = append(long, chunk...)
		return long, long, nil
	}
}

func newTraceCursor(f file) *traceCursor {
	return &traceCursor{agent: f.agent, turns: map[string]*traceTurn{}, tools: map[string]TraceSpan{}, parents: map[string]string{}}
}

func (c *traceCursor) pi(line []byte, bodies bool) []TraceSpan {
	var o struct {
		Type, ID, ParentID, CustomType string
		Timestamp                      time.Time
		Message                        struct {
			Role, ToolCallID, ToolName, Model, Provider, ResponseID, ResponseModel, StopReason string
			Timestamp                                                                          int64
			IsError                                                                            bool
			Content                                                                            json.RawMessage
			Usage                                                                              piUsage
		}
		Data struct{ EndAt, TotalMS int64 }
	}
	if json.Unmarshal(line, &o) != nil {
		return nil
	}
	if o.Type == "session" {
		c.session = o.ID
		return nil
	}
	m := o.Message
	if o.Type == "custom" && o.CustomType == "timing-final" {
		id := c.parents[o.ParentID]
		if id == "" {
			id = c.current
		}
		if t := c.turns[id]; t != nil {
			end := time.UnixMilli(o.Data.EndAt).UTC()
			if o.Data.EndAt <= 0 || end.Before(t.last) || o.Data.TotalMS < 0 {
				return nil
			}
			if o.Data.TotalMS > 0 {
				t.start = end.Add(-time.Duration(o.Data.TotalMS) * time.Millisecond)
			}
			s := c.root(t, end, t.failed)
			delete(c.turns, id)
			return []TraceSpan{s}
		}
		return nil
	}
	if o.Type != "message" {
		if id := c.parents[o.ParentID]; id != "" {
			c.parents[o.ID] = id
		}
		return nil
	}
	if m.Role == "user" {
		var interrupted []TraceSpan
		if previous := c.turns[c.current]; previous != nil {
			if !previous.completed && c.current != o.ID {
				root := c.root(previous, o.Timestamp, true)
				root.Inferred = true
				interrupted = append(interrupted, root)
				for key, tool := range c.tools {
					if tool.Turn == previous.id {
						tool.End = o.Timestamp
						tool.Error = true
						interrupted = append(interrupted, tool)
						delete(c.tools, key)
					}
				}
			}
			if previous.completed {
				interrupted = append(interrupted, c.root(previous, previous.last, previous.failed))
			}
			delete(c.turns, c.current)
		}
		c.current = o.ID
		c.parents[o.ID] = o.ID
		t := c.turn(o.ID, o.Timestamp)
		if bodies {
			t.input = string(m.Content)
		}
		root := c.root(t, t.start, false)
		root.Pending = true
		return append(interrupted, root)
	}
	id := c.parents[o.ParentID]
	if id == "" {
		id = c.current
	}
	if id == "" {
		return nil
	}
	c.parents[o.ID] = id
	if len(c.parents) > 4096 {
		c.parents = map[string]string{o.ID: id}
	}
	t := c.turn(id, o.Timestamp)
	if m.Role == "toolResult" {
		s, ok := c.tools[m.ToolCallID]
		if !ok {
			return nil
		}
		delete(c.tools, m.ToolCallID)
		s.End = o.Timestamp
		s.Error = m.IsError
		if bodies {
			s.Output = string(m.Content)
		}
		t.last = o.Timestamp
		return []TraceSpan{s}
	}
	if m.Role != "assistant" {
		return nil
	}
	start := time.UnixMilli(m.Timestamp).UTC()
	if m.Timestamp == 0 {
		start = t.last
	}
	name := "model " + m.Model
	key := m.ResponseID
	if key == "" {
		key = o.ID
	}
	s := c.span(id, key, name, "generation", start, o.Timestamp)
	s.Model = m.Model
	s.Provider = m.Provider
	s.Served = m.ResponseModel
	s.Tokens = Tokens{Input: m.Usage.Input, Output: m.Usage.Output, CacheRead: m.Usage.CacheRead, CacheWrite: m.Usage.CacheWrite}
	s.Error = m.StopReason == "error" || m.StopReason == "aborted"
	t.failed = s.Error
	var content []struct {
		Type, ID, Name string
		Arguments      json.RawMessage
	}
	json.Unmarshal(m.Content, &content)
	toolCalls := 0
	for _, part := range content {
		if part.Type == "toolCall" {
			toolCalls++
			if len(c.tools) >= 256 {
				continue
			}
			tool := c.span(id, part.ID, part.Name, "tool", o.Timestamp, o.Timestamp)
			tool.Inferred = true
			if bodies {
				tool.Input = string(part.Arguments)
			}
			c.tools[part.ID] = tool
		}
	}
	if bodies {
		s.Output = string(m.Content)
		s.Input = t.input
	}
	t.last = o.Timestamp
	spans := []TraceSpan{s}
	if toolCalls == 0 && m.StopReason != "toolUse" {
		t.completed = true
		t.finishAfter = time.Now().Add(piTimingGrace)
		if bodies {
			t.output = string(m.Content)
		}
	}
	return spans
}

func (c *traceCursor) finishPi(now time.Time) []TraceSpan {
	if c.agent != "pi" {
		return nil
	}
	var spans []TraceSpan
	for id, t := range c.turns {
		if t.completed && !now.Before(t.finishAfter) {
			spans = append(spans, c.root(t, t.last, t.failed))
			delete(c.turns, id)
		}
	}
	return spans
}
