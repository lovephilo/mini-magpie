package protocol

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Some replicas of GLM's flash models stitch the fragments of a streamed
// tool call's arguments with CR: each JSON \r escape in the text is a CR
// they put at a token boundary (yetone/magpie#4256), and the client reads
// one broken line a CR. An argument's text says a line ending as the pair
// \r\n, which stays; a \n or a \t stands for itself; a \\r is a backslash
// and an r, no CR at all. Every other \r escape goes, with the little
// content that carries a lone CR of its own losing it, which is the
// cure's cost. The cure runs only on the routes the defect was seen on:
// another model's reply goes as it came, healthy or not.

// GLMFlash is whether id, the model as magpie or its upstream names it,
// is one of those flash models, under whatever vendor prefix a relay or
// router gives it.
func GLMFlash(id string) bool {
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		id = id[i+1:]
	}
	return strings.HasPrefix(strings.ToLower(id), "glm-5.3-flash")
}

// GLMServed is whether a request for model on p goes to one of those
// models, by magpie's id for it or the name it is sent upstream under.
func GLMServed(wires map[string]string, p provider.Provider, model string) bool {
	return GLMFlash(model) || GLMFlash(provider.UpstreamNameIn(wires, p.ID, model))
}

// CRDropper takes a stream of an argument's text, a piece at a time, and
// gives it back without the \r escapes, keeping them the pair \r\n begins.
// An escape cut between two pieces waits in pend for the next one.
type CRDropper struct {
	pend string
}

func (d *CRDropper) Write(s string) string {
	if d.pend != "" {
		s, d.pend = d.pend+s, ""
	}
	return d.scan(s, false)
}

// Flush gives back what is pending at the end of the stream: a trailing
// \r escape is alone (nothing follows to pair with it), and goes; a
// trailing backslash is said as it came.
func (d *CRDropper) Flush() string {
	s := d.pend
	d.pend = ""
	return d.scan(s, true)
}

func (d *CRDropper) scan(s string, final bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if c := s[i]; c != '\\' {
			b.WriteByte(c)
			i++
			continue
		}
		if i+1 >= len(s) {
			if final {
				b.WriteByte(s[i])
				i++
				continue
			}
			d.pend = s[i:] // the next piece says what the escape is
			return b.String()
		}
		if s[i+1] == 'r' {
			if i+4 <= len(s) {
				if s[i+2] == '\\' && s[i+3] == 'n' {
					b.WriteString(s[i : i+4]) // \r\n: a line ending, kept
					i += 4
				} else {
					i += 2 // a CR stitched between fragments goes
				}
				continue
			}
			if final { // nothing after it: alone
				i += 2
				continue
			}
			d.pend = s[i:] // whether a \n follows is the next piece's to tell
			return b.String()
		}
		b.WriteByte(s[i])
		b.WriteByte(s[i+1])
		i += 2
	}
	return b.String()
}

// DropCR is a call's whole arguments text with the stitched CR gone, for
// the replies said at once: the text arrives complete, so the dropper's
// whole stream is one piece.
func DropCR(s string) string {
	var d CRDropper
	return d.Write(s) + d.Flush()
}

// CRBytes takes a custom tool's raw input text, a piece at a time, and
// gives it back without the lone CR bytes: a CRLF pair is the line ending
// it says, and stays. A patch carries real bytes, not JSON escapes, so
// the same cure reads them as bytes; a backslash and an r are two of the
// text's own characters and stand.
type CRBytes struct {
	pend string
}

func (d *CRBytes) Write(s string) string {
	if d.pend != "" {
		s, d.pend = d.pend+s, ""
	}
	return d.scan(s, false)
}

// Flush gives back what is pending at the end of the stream: a trailing
// CR is alone, and goes.
func (d *CRBytes) Flush() string {
	s := d.pend
	d.pend = ""
	return d.scan(s, true)
}

func (d *CRBytes) scan(s string, final bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\r' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) {
			if s[i+1] == '\n' {
				b.WriteString("\r\n") // a line ending, kept
				i++
			} // else a CR stitched between fragments goes
			continue
		}
		if final { // alone at the end: gone
			continue
		}
		d.pend = s[i:] // whether an LF follows is the next piece's to tell
		return b.String()
	}
	return b.String()
}

// DropRawCR is a custom tool's whole input text with the lone CR bytes
// gone.
func DropRawCR(s string) string {
	var d CRBytes
	return d.Write(s) + d.Flush()
}

// CREncoder hands its encoder one of those models' reply with the stitched
// CR of its calls' arguments dropped, streamed in pieces. An escape cut at
// a piece's end waits in the dropper for the next, so the events that end
// a call say what it holds: a \r that turned out alone is already gone,
// and a bare \ is said as it came.
type CREncoder struct {
	StreamEncoder
	args CRDropper
}

func (e *CREncoder) Event(ev Event) {
	switch ev.Kind {
	case KToolArgs:
		if ev.Text = e.args.Write(ev.Text); ev.Text == "" {
			return // held: what the next piece may finish
		}
	case KToolStart:
		e.say(e.args.Flush()) // the last call's tail, before this one opens
		e.args = CRDropper{}
	case KStop:
		e.say(e.args.Flush())
	}
	e.StreamEncoder.Event(ev)
}

// say gives a call's held tail to its encoder: say gets "" for a tail
// that turned out to be a lone \r, and says anything else as it came.
func (e *CREncoder) say(tail string) {
	if tail != "" {
		e.StreamEncoder.Event(Event{Kind: KToolArgs, Text: tail})
	}
}

// CRResult is a whole reply from one of those models with the stitched CR
// of its calls' arguments dropped.
func CRResult(res Result) Result {
	var parts []Part
	for i, p := range res.Parts {
		if p.Kind != ToolCall || len(p.Args) == 0 {
			continue
		}
		if a := DropCR(string(p.Args)); a != string(p.Args) {
			if parts == nil {
				parts = append([]Part(nil), res.Parts...)
			}
			parts[i].Args = json.RawMessage(a)
		}
	}
	if parts != nil {
		res.Parts = parts
	}
	return res
}

// crSeq is the two bytes every JSON \r escape begins with.
var crSeq = []byte{'\\', 'r'}

// CRTidy drops, in one of those models' reply relayed as it came, the
// stitched CR of its calls' arguments: Responses' function_call items and
// argument deltas (a custom tool's input the same way), Chat's tool_calls,
// and Messages' tool_use input. Which events carry arguments is read from
// the event's own type or shape, never from a text's words. A stream's
// lines pass as they came unless one carries the escape or answers a cut
// one; a reply that isn't a stream is held whole and gone through at the
// end. A line's end is looked for in the new bytes of a read alone, and a
// region without the escape comes back as it came, so a healthy reply
// pays a scan and a copy it was going to pay anyway.
type CRTidy struct {
	Proto provider.Protocol
	SSE   bool
	buf   []byte
	calls map[string]*CRDropper // a streamed call's cut escape, by its index or item id
	texts map[string]*CRBytes   // a custom tool's input, by its item id
	// looked is how many bytes were searched for a line's end or the
	// escape, what a test bounds by the stream's length (#5282)
	looked int
}

// Looked reports how many bytes CRTidy scanned while searching for line
// boundaries or CR escapes (used to verify linear-time scanning).
func (t *CRTidy) Looked() int { return t.looked }

func (t *CRTidy) Write(b []byte) []byte {
	if !t.SSE {
		t.buf = append(t.buf, b...)
		return nil
	}
	old := len(t.buf)
	t.buf = append(t.buf, b...)
	// the bytes before these were searched for a line's end when they came
	t.looked += len(b)
	i := bytes.LastIndexByte(b, '\n')
	if i < 0 {
		return nil
	}
	end := old + i + 1
	// what a line's end leaves waits where the said lines were, so a
	// region the filter did not change is said from a copy of itself
	// then; when nothing waits it is said from where it lies
	out := t.lines(t.buf[:end], end < len(t.buf))
	t.buf = append(t.buf[:0], t.buf[end:]...)
	return out
}

func (t *CRTidy) Flush() []byte {
	b := t.buf
	t.buf, t.calls, t.texts = nil, nil, nil
	if !t.SSE {
		if nb, ok := t.event(b); ok {
			return nb
		}
		return b
	}
	return t.lines(b, false)
}

// cut is whether a call's text waits for the piece that says what its cut
// escape is: the lines of that call must be read even when they carry no
// escape of their own.
func (t *CRTidy) cut() bool {
	for _, d := range t.calls {
		if d.pend != "" {
			return true
		}
	}
	for _, d := range t.texts {
		if d.pend != "" {
			return true
		}
	}
	return false
}

// lines is a region's lines, each said once. copy says whether the region
// still has a tail waiting behind it, in whose room an unchanged region
// would not survive being said from where it lies.
func (t *CRTidy) lines(b []byte, copy bool) []byte {
	t.looked += len(b)
	if !wirejson.BodyHasBytes(b, crSeq) && !t.cut() {
		if copy {
			return append([]byte(nil), b...)
		}
		return b
	}
	var out []byte
	rest := b
	for len(rest) > 0 {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i+1], rest[i+1:]
		} else {
			rest = nil
		}
		nb, changed := t.line(line)
		if !changed {
			if out != nil {
				out = append(out, line...)
			}
			continue
		}
		if out == nil { // the lines before the first changed one, as they came
			out = append([]byte(nil), b[:len(b)-len(rest)-len(line)]...)
		}
		out = append(out, nb...)
	}
	if out == nil {
		if copy {
			return append([]byte(nil), b...)
		}
		return b
	}
	return out
}

// line is the line, its ending kept, with the stitched CR of the arguments
// its event carries gone. A line with none of the escape, and no cut one
// to answer, goes as it came.
func (t *CRTidy) line(l []byte) ([]byte, bool) {
	t.looked += len(l)
	if !wirejson.BodyHasBytes(l, crSeq) && !t.cut() {
		return l, false
	}
	body := bytes.TrimRight(l, "\r\n")
	data, ok := bytes.CutPrefix(body, []byte("data:"))
	if !ok {
		return l, false
	}
	nb, ok := t.event(bytes.TrimSpace(data))
	if !ok {
		return l, false
	}
	return append(append([]byte("data: "), nb...), l[len(body):]...), true
}

// event is an event, or a reply that came whole, with its calls'
// arguments' stitched CR dropped, and whether that changed it.
func (t *CRTidy) event(data []byte) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // the event's own numbers as they came
	var ev map[string]any
	if dec.Decode(&ev) != nil || ev == nil {
		return nil, false
	}
	var changed bool
	switch t.Proto {
	case provider.Responses:
		changed = t.responses(ev)
	case provider.Chat:
		changed = t.chat(ev)
	case provider.Anthropic:
		changed = t.anthropic(ev)
	}
	if !changed {
		return nil, false
	}
	nb, err := wirejson.MarshalPlain(ev)
	if err != nil {
		return nil, false
	}
	return nb, true
}

// stream is the state of the streamed call at key, made on first sight.
func (t *CRTidy) stream(key string) *CRDropper {
	if t.calls == nil {
		t.calls = map[string]*CRDropper{}
	}
	d := t.calls[key]
	if d == nil {
		d = &CRDropper{}
		t.calls[key] = d
	}
	return d
}

// rawText is the same for a custom tool's input text.
func (t *CRTidy) rawText(key string) *CRBytes {
	if t.texts == nil {
		t.texts = map[string]*CRBytes{}
	}
	d := t.texts[key]
	if d == nil {
		d = &CRBytes{}
		t.texts[key] = d
	}
	return d
}

func (t *CRTidy) responses(ev map[string]any) bool {
	changed := false
	// a call said whole: a function call's arguments are JSON text, a
	// custom tool's input the raw text
	item := func(it map[string]any) {
		if it == nil {
			return
		}
		switch it["type"] {
		case "function_call":
			changed = SetArgString(it, "arguments", DropCR) || changed
		case "custom_tool_call":
			changed = SetArgString(it, "input", DropRawCR) || changed
		}
	}
	it, _ := ev["item"].(map[string]any)
	item(it)
	// the event's own type says what its delta carries: a call's
	// fragments travel here, a text or reasoning delta never
	switch ev["type"] {
	case "response.function_call_arguments.delta":
		if SetArgString(ev, "delta", t.stream(CallKeyOf(ev)).Write) {
			changed = true
		}
	case "response.custom_tool_call_input.delta":
		if SetArgString(ev, "delta", t.rawText(CallKeyOf(ev)).Write) {
			changed = true
		}
	case "response.function_call_arguments.done":
		delete(t.calls, CallKeyOf(ev))
		if SetArgString(ev, "arguments", DropCR) {
			changed = true
		}
	case "response.custom_tool_call_input.done":
		delete(t.texts, CallKeyOf(ev))
		if SetArgString(ev, "input", DropRawCR) {
			changed = true
		}
	}
	res, _ := ev["response"].(map[string]any)
	if res == nil && ev["object"] == "response" {
		res = ev // a whole reply
	}
	if res != nil {
		out, _ := res["output"].([]any)
		for _, o := range out {
			im, _ := o.(map[string]any)
			item(im)
		}
	}
	return changed
}

func (t *CRTidy) chat(ev map[string]any) bool {
	changed := false
	choices, _ := ev["choices"].([]any)
	for _, c := range choices {
		cm, _ := c.(map[string]any)
		if cm == nil {
			continue
		}
		// a stream's delta, its arguments in pieces by the call's index
		if d, _ := cm["delta"].(map[string]any); d != nil {
			calls, _ := d["tool_calls"].([]any)
			for j, tc := range calls {
				tm, _ := tc.(map[string]any)
				fn, _ := tm["function"].(map[string]any)
				if fn == nil {
					continue
				}
				idx := JSONText(tm["index"])
				if tm["index"] == nil {
					idx = strconv.Itoa(j)
				}
				if SetArgString(fn, "arguments", t.stream(JSONText(cm["index"])+"/"+idx).Write) {
					changed = true
				}
			}
		}
		// a whole reply's message
		if m, _ := cm["message"].(map[string]any); m != nil {
			calls, _ := m["tool_calls"].([]any)
			for _, tc := range calls {
				tm, _ := tc.(map[string]any)
				if fn, _ := tm["function"].(map[string]any); fn != nil && SetArgString(fn, "arguments", DropCR) {
					changed = true
				}
			}
		}
	}
	return changed
}

func (t *CRTidy) anthropic(ev map[string]any) bool {
	changed := false
	// a whole reply's tool_use blocks, their input an object
	block := func(b map[string]any) {
		if b == nil || b["type"] != "tool_use" || b["input"] == nil {
			return
		}
		in, err := wirejson.MarshalPlain(b["input"])
		if err != nil {
			return
		}
		if out := DropCR(string(in)); out != string(in) {
			b["input"] = json.RawMessage(out)
			changed = true
		}
	}
	content, _ := ev["content"].([]any)
	for _, c := range content {
		cm, _ := c.(map[string]any)
		block(cm)
	}
	cb, _ := ev["content_block"].(map[string]any)
	block(cb)
	// a stream's input, in pieces by the block's index
	if ev["type"] == "content_block_delta" {
		if d, _ := ev["delta"].(map[string]any); d != nil && d["type"] == "input_json_delta" {
			if SetArgString(d, "partial_json", t.stream(JSONText(ev["index"])).Write) {
				changed = true
			}
		}
	}
	// the block's end: a cut escape waited for a piece that never comes.
	// A \r it held was alone, and its going is the cure; a bare \ the
	// client never saw said, which only malformed arguments reach.
	if ev["type"] == "content_block_stop" {
		delete(t.calls, JSONText(ev["index"]))
	}
	return changed
}
