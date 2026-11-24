package protocol

import (
	"bytes"

	"github.com/lovephilo/mini-magpie/internal/gateway/stream"
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/tidwall/gjson"
)

// An assistant message in a Responses reply says its phase, as OpenAI's
// own models' do: "commentary" for what the model said on the way (before
// a call), "final_answer" for the answer that ends the turn. Codex folds a
// finished turn's commentary and calls under "Worked for …" and leaves the
// final answer out, and reads a message with no phase as an answer, so a
// model magpie translates had every progress line left unfolded (#2437).
//
// A message's phase is known only from what comes after it: a call, a
// search or another message makes it commentary; the reply ending with
// nothing but reasoning after it makes it the final answer. A reply cut
// short (incomplete, failed, cut mid-stream) guesses no final answer, and
// a phase the upstream wrote is kept.

const (
	PhaseCommentary = "commentary"
	PhaseFinal      = "final_answer"
)

// HeldMost is how many events may wait behind a message whose phase isn't
// known yet; past it they go on, and the message without a phase.
const HeldMost = 512

// Unphased reports whether an output item is an assistant message with no
// phase of its own.
func Unphased(it map[string]any) bool {
	if it == nil || it["type"] != "message" {
		return false
	}
	if r, ok := it["role"]; ok && r != "assistant" {
		return false
	}
	p, _ := it["phase"].(string)
	return p == ""
}

// AnyUnphased reports whether a reply's output has an item Unphased
// would give a phase, read in place: a reply whose messages all have one
// (OpenAI's own) goes as it came without being decoded whole.
func AnyUnphased(output gjson.Result) bool {
	if !output.IsArray() {
		return false
	}
	found := false
	output.ForEach(func(_, it gjson.Result) bool {
		typ, role, phase := it.Get("type"), it.Get("role"), it.Get("phase")
		if typ.Type != gjson.String || typ.Str != "message" {
			return true
		}
		if role.Exists() && (role.Type != gjson.String || role.Str != "assistant") {
			return true
		}
		found = phase.Type != gjson.String || phase.Str == ""
		return !found
	})
	return found
}

// PhaseOutput gives each assistant message in a reply's output its phase,
// and reports whether it gave any. done is whether the reply ended
// completed: only then is the last message the final answer.
func PhaseOutput(output []any, done bool) bool {
	last := -1 // the last item that isn't reasoning
	for i, it := range output {
		if m, _ := it.(map[string]any); m != nil && m["type"] != "reasoning" {
			last = i
		}
	}
	changed := false
	for i, it := range output {
		m, _ := it.(map[string]any)
		if !Unphased(m) {
			continue
		}
		switch {
		case i < last:
			m["phase"] = PhaseCommentary
		case i == last && done:
			m["phase"] = PhaseFinal
		default:
			continue
		}
		changed = true
	}
	return changed
}

// PhaseTidy gives, in a relayed Responses reply, its assistant messages a
// phase where the upstream wrote none. In a stream a message's
// output_item.done waits, with what comes after it, until the next item
// that isn't reasoning (commentary) or the reply's end (final answer); a
// reply that isn't a stream is held whole and gone through at the end.
type PhaseTidy struct {
	SSE  bool
	buf  []byte   // a stream's part of an event, or a whole reply
	held [][]byte // events waiting on the first's message's phase
}

func (t *PhaseTidy) Write(b []byte) []byte {
	t.buf = append(t.buf, b...)
	if !t.SSE {
		return nil
	}
	out, rest := stream.TidyEvents(t.buf, t.event)
	t.buf = rest
	return out
}

func (t *PhaseTidy) Flush() []byte {
	b := t.buf
	t.buf = nil
	if !t.SSE {
		if out, ok := phaseWhole(b); ok {
			return out
		}
		return b
	}
	// a stream that ended with a message still waiting: nothing says it
	// ended the turn, so it goes as it came
	out := t.release("")
	return append(out, b...)
}

func (t *PhaseTidy) event(ev []byte) []byte {
	data := stream.EventData(ev)
	typ := gjson.GetBytes(data, "type").String()
	if t.held != nil {
		switch typ {
		case "response.output_item.added":
			if gjson.GetBytes(data, "item.type").String() == "reasoning" {
				return t.hold(ev)
			}
			return append(t.release(PhaseCommentary), t.event(ev)...)
		case "response.completed":
			return append(t.release(PhaseFinal), t.ended(ev, data, true)...)
		case "response.incomplete", "response.failed", "error":
			return append(t.release(""), t.ended(ev, data, false)...)
		}
		return t.hold(ev)
	}
	switch typ {
	case "response.output_item.done":
		it := gjson.GetBytes(data, "item")
		if it.Get("type").String() == "message" && it.Get("role").String() != "user" && it.Get("phase").String() == "" {
			t.held = [][]byte{append([]byte(nil), ev...)}
			return nil
		}
	case "response.completed":
		return t.ended(ev, data, true)
	case "response.incomplete":
		return t.ended(ev, data, false)
	}
	return ev
}

func (t *PhaseTidy) hold(ev []byte) []byte {
	t.held = append(t.held, append([]byte(nil), ev...))
	if len(t.held) > HeldMost {
		return t.release("")
	}
	return nil
}

// release is the waiting events, the message among them given phase (or
// left as it came, for "").
func (t *PhaseTidy) release(phase string) []byte {
	held := t.held
	t.held = nil
	if len(held) == 0 {
		return nil
	}
	if phase != "" {
		if nb, ok := phasedEvent(stream.EventData(held[0]), phase); ok {
			held[0] = stream.WithData(held[0], nb)
		}
	}
	return bytes.Join(held, nil)
}

// ended is the reply's last event, its output's messages given their phase
// as the stream gave them.
func (t *PhaseTidy) ended(ev, data []byte, done bool) []byte {
	if !AnyUnphased(gjson.GetBytes(data, "response.output")) {
		return ev
	}
	var e map[string]any
	if wirejson.DecodeNumbers(data, &e) != nil {
		return ev
	}
	res, _ := e["response"].(map[string]any)
	out, _ := res["output"].([]any)
	if !PhaseOutput(out, done) {
		return ev
	}
	nb, err := wirejson.MarshalPlain(e)
	if err != nil {
		return ev
	}
	return stream.WithData(ev, nb)
}

// phasedEvent is an output_item.done event with its message given phase.
func phasedEvent(data []byte, phase string) ([]byte, bool) {
	var e map[string]any
	if wirejson.DecodeNumbers(data, &e) != nil {
		return nil, false
	}
	it, _ := e["item"].(map[string]any)
	if !Unphased(it) {
		return nil, false
	}
	it["phase"] = phase
	nb, err := wirejson.MarshalPlain(e)
	return nb, err == nil
}

// phaseWhole is a whole Responses reply with its messages' phases.
func phaseWhole(b []byte) ([]byte, bool) {
	var res map[string]any
	if wirejson.DecodeNumbers(b, &res) != nil || res == nil || res["object"] != "response" {
		return nil, false
	}
	out, _ := res["output"].([]any)
	if !PhaseOutput(out, res["status"] == "completed") {
		return nil, false
	}
	nb, err := wirejson.MarshalPlain(res)
	return nb, err == nil
}
