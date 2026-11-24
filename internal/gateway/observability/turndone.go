package observability

// A turn's end, for the notification that an agent is done (itieniu on X):
// the user sets a long task going and works in another window, and wants
// to hear when it has finished.
//
// The gateway sees only requests, not turns. A turn is the requests one
// agent's session sends from the user's prompt to its last reply: each
// reply that asks the agent to run a tool is followed by another request
// once the tool has run, and the last reply asks for none. So a session's
// turn is done when a reply that called no tool has ended, nothing of the
// session is going, and nothing more came for turnQuiet after it. A
// request magpie makes itself (System One, titles answered here), one an
// agent makes on the side (Kind: titles, compaction …) and a Claude Code
// subagent's (its x-claude-code-agent-id) aren't the turn's: a subagent's
// last reply is not its parent's.

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// TurnEnd is a turn that ran at least as long as Settings' TurnDoneAlert.
type TurnEnd struct {
	Agent   string // magpie's id for it: claude, codex, opencode …
	Session string // the agent's session id, "" when it sends none
	Folder  string // the folder it says it works in, "" when it doesn't
	Took    time.Duration
}

var turnDone hook.Slot[func(TurnEnd)]

// SetTurnDone installs the callback notified when a long agent turn finishes
// (wired by internal/gui), returning a restore function.
func SetTurnDone(fn func(TurnEnd)) (restore func()) {
	return turnDone.Set(fn)
}

// turnQuiet is how long after a reply that called no tool nothing more of
// its session comes before its turn is done (in ns; 0 uses default 4s): an
// agent sends its next request at once, the reply's own follow-ups (a title,
// a suggestion) within a second or two.
var turnQuiet atomic.Int64

// TurnQuiet returns the current quiet window before a turn ends.
func TurnQuiet() time.Duration {
	if d := time.Duration(turnQuiet.Load()); d > 0 {
		return d
	}
	return 4 * time.Second
}

// SetTurnQuiet overrides the quiet window (for tests) and returns a restore
// function.
func SetTurnQuiet(d time.Duration) (restore func()) {
	prev := turnQuiet.Swap(int64(d))
	return func() { turnQuiet.Store(prev) }
}

var turnAfterSlot hook.Slot[func() time.Duration]

// SetTurnAfter overrides the minimum turn duration threshold (for tests) and
// returns a restore function.
func SetTurnAfter(fn func() time.Duration) (restore func()) {
	return turnAfterSlot.Set(fn)
}

// TurnAfter is how long a turn runs before its end is said; 0 says none.
func TurnAfter() time.Duration {
	if fn, ok := turnAfterSlot.Get(); ok {
		return fn()
	}
	if !turnDone.IsSet() {
		return 0
	}
	return time.Duration(settings.Shared().TurnDoneAlert) * time.Second
}

// TurnStale: a session with nothing for this long starts its next turn
// over, whatever its last request was (a reply read wrong as calling a
// tool, an agent closed mid-turn)
const TurnStale = 30 * time.Minute

type turnState struct {
	start, last time.Time
	going       int
	folder      string
	timer       *time.Timer
}

// TurnRoute carries the routing metadata needed to track an agent turn.
type TurnRoute struct {
	Turn    bool
	Agent   string
	Session string
	Conv    string
	DirOf   func() string
}

// Turns follows each conversation's turns. An agent that sends no session
// id has its concurrent turns told apart by the conversation a request
// belongs to (Conv, the first user turn's digest): without it every task
// an agent runs at once would share one clock, and a finished task's
// notification would read the longest task still going (#2001).
type Turns struct {
	mu sync.Mutex
	m  map[string]*turnState
}

// Len returns the number of active/pending turns tracked.
func (ts *Turns) Len() int {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return len(ts.m)
}

func sessionTurnKey(r TurnRoute) string {
	session := r.Session
	if session == "" {
		session = r.Conv
	}
	return r.Agent + "\x00" + session
}

// Begin is a request of a turn starting.
func (ts *Turns) Begin(r TurnRoute, now time.Time) {
	dir := r.DirOf
	if !r.Turn {
		return
	}
	if TurnAfter() <= 0 {
		return
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.m == nil {
		ts.m = map[string]*turnState{}
	}
	for k, st := range ts.m {
		if st.going == 0 && now.Sub(st.last) > TurnStale {
			if st.timer != nil {
				st.timer.Stop()
			}
			delete(ts.m, k)
		}
	}
	k := sessionTurnKey(r)
	st := ts.m[k]
	if st == nil {
		st = &turnState{start: now, last: now}
		if dir != nil {
			st.folder = dir()
		}
		ts.m[k] = st
	}
	if st.timer != nil {
		st.timer.Stop() // the agent went on: not done yet
		st.timer = nil
	}
	st.going++
}

// End is a request of a turn ending; final when its reply went whole to
// the agent, finished, and called no tool (TurnFinal).
func (ts *Turns) End(r TurnRoute, final bool, now time.Time) {
	if !r.Turn {
		return
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	st := ts.m[sessionTurnKey(r)]
	if st == nil {
		return // begun while turns weren't followed
	}
	st.going = max(st.going-1, 0)
	st.last = now
	if st.going > 0 || !final {
		return
	}
	// read here, not in the timer: what is in force as the reply ends
	done, _ := turnDone.Get()
	k, agent, session, after := sessionTurnKey(r), r.Agent, r.Session, TurnAfter()
	var t *time.Timer
	t = time.AfterFunc(TurnQuiet(), func() {
		ts.mu.Lock()
		cur := ts.m[k]
		if cur == nil || cur.timer != t {
			ts.mu.Unlock()
			return // stopped, or another took its place
		}
		delete(ts.m, k)
		ts.mu.Unlock()
		if took := cur.last.Sub(cur.start); after > 0 && took >= after && done != nil {
			done(TurnEnd{Agent: agent, Session: session, Folder: cur.folder, Took: took})
		}
	})
	st.timer = t
}

// toolScan sees whether a reply going to the agent asks it to run a tool,
// in any of the wire formats: an Anthropic tool_use block or stop_reason,
// a Chat finish_reason of tool_calls (function_call before it), a
// Responses output item a client runs, a Gemini functionCall part. Only a
// JSON value is looked at ("type":"tool_use"), never a key, as a Chat
// delta may hold "tool_calls":[] with none; a string's escaped quotes
// (\"tool_use\") never match.
//
// It sees too whether the reply ended unfinished (#4866, emo172): an error
// event under a 200 (Anthropic's and Responses' "type":"error", Chat's and
// Gemini's "error":{…}), a Responses reply failed or incomplete, a reply
// cut at its length (max_tokens, length, MAX_TOKENS); and whether the
// agent went away before the reply's last event, Esc or a closed window.
// None of these is the task done, whatever status the request ends with.
type ToolScan struct {
	tail  []byte
	saw   bool
	cut   bool            // the reply said it ended unfinished
	ended bool            // the reply's last event, or a stop reason, went by
	ctx   context.Context // the agent's request: done when it went away
}

// NewToolScan creates a ToolScan tied to the agent's request context.
func NewToolScan(ctx context.Context) *ToolScan { return &ToolScan{ctx: ctx} }

var toolValues = [][]byte{
	[]byte(`"tool_use"`), []byte(`"tool_calls"`), []byte(`"function_call"`),
	[]byte(`"custom_tool_call"`), []byte(`"local_shell_call"`), []byte(`"shell_call"`),
	[]byte(`"apply_patch_call"`), []byte(`"computer_call"`), []byte(`"mcp_approval_request"`),
}

var geminiCall = []byte(`"functionCall"`)

// replyMark is a member of a reply's JSON: a key and how its value starts.
// The key is matched with its quotes, so a key a string holds, escaped
// (\"type\"), never matches.
type replyMark struct{ key, value []byte }

func mark(key, value string) replyMark { return replyMark{[]byte(key), []byte(value)} }

// cutMarks say a reply ended unfinished, in each wire format.
var cutMarks = []replyMark{
	mark(`"type"`, `"error"`), // Anthropic's and Responses' error event
	mark(`"type"`, `"response.failed"`), mark(`"type"`, `"response.incomplete"`), mark(`"type"`, `"response.cancelled"`),
	mark(`"error"`, `{`), // Chat's and Gemini's error, a failed response's; a success has "error":null
	mark(`"stop_reason"`, `"max_tokens"`), mark(`"stop_reason"`, `"model_context_window_exceeded"`),
	mark(`"finish_reason"`, `"length"`), mark(`"finishReason"`, `"MAX_TOKENS"`),
}

// endMarks say a reply got to its end; a cut one ends it too.
var endMarks = []replyMark{
	mark(`"type"`, `"response.completed"`), mark(`"type"`, `"message_stop"`),
	mark(`"stop_reason"`, `"`), mark(`"finish_reason"`, `"`), mark(`"finishReason"`, `"`),
}

// clientTool is a Responses item Codex runs itself that isn't one of
// toolValues: a tool_search_call it runs ("execution":"client"), which a
// search the backend ran itself doesn't say.
var clientTool = mark(`"execution"`, `"client"`)

func (s *ToolScan) Add(p []byte) {
	if s == nil || len(p) == 0 || s.saw && s.cut {
		return
	}
	b := append(s.tail, p...)
	s.saw = s.saw || toolIn(b) || marked(b, clientTool)
	if !s.cut {
		for _, m := range cutMarks {
			if marked(b, m) {
				s.cut, s.ended = true, true
				break
			}
		}
	}
	if !s.ended {
		for _, m := range endMarks {
			if marked(b, m) {
				s.ended = true
				break
			}
		}
		s.ended = s.ended || wirejson.BodyHas(b, "data: [DONE]") || wirejson.BodyHas(b, "data:[DONE]") ||
			wirejson.BodyHas(b, "event: message_stop") || wirejson.BodyHas(b, "event:message_stop")
	}
	keep := min(len(b), 64) // longer than any value with its colon and spaces
	s.tail = append(s.tail[:0:0], b[len(b)-keep:]...)
}

// marked reports whether b holds m's key, a colon and a value starting as
// m's does, with any spaces between.
func marked(b []byte, m replyMark) bool {
	for i := 0; ; {
		j := wirejson.BodyIndexBytes(b[i:], m.key)
		if j < 0 {
			return false
		}
		i += j + len(m.key)
		rest := bytes.TrimLeft(b[i:], " \t\r\n")
		if len(rest) == 0 || rest[0] != ':' {
			continue
		}
		if bytes.HasPrefix(bytes.TrimLeft(rest[1:], " \t\r\n"), m.value) {
			return true
		}
	}
}

func toolIn(b []byte) bool {
	for _, v := range toolValues {
		for i := 0; ; {
			j := wirejson.BodyIndexBytes(b[i:], v)
			if j < 0 {
				break
			}
			at := i + j
			if k := bytes.TrimRight(b[:at], " \t\r\n"); len(k) > 0 && k[len(k)-1] == ':' {
				return true
			}
			i = at + 1
		}
	}
	for i := 0; ; {
		j := wirejson.BodyIndexBytes(b[i:], geminiCall)
		if j < 0 {
			return false
		}
		at := i + j + len(geminiCall)
		if k := bytes.TrimLeft(b[at:], " \t\r\n"); len(k) > 0 && k[0] == ':' {
			return true
		}
		i = at
	}
}

// Called reports whether the reply called a tool; false for a nil scan.
func (s *ToolScan) Called() bool { return s != nil && s.saw }

// Cut reports whether the reply signaled an error or cut-off stop reason.
func (s *ToolScan) Cut() bool { return s != nil && s.cut }

// Ended reports whether the reply's terminal event or stop reason went by.
func (s *ToolScan) Ended() bool { return s != nil && s.ended }

// Unfinished reports whether the reply ended without the task done: it said
// it failed or was cut, or the agent went away before its end; false for a
// nil scan.
func (s *ToolScan) Unfinished() bool {
	return s != nil && (s.cut || s.ctx != nil && s.ctx.Err() != nil && !s.ended)
}

// TurnFinal says whether a reply ends its turn: it went whole to the
// agent and called no tool. A failure, a reply cut short or failed under a
// 200, and the agent gone before the reply's end (Esc, a closed window)
// are none (#4866).
func TurnFinal(status int, errMsg string, tools *ToolScan) bool {
	return status < 400 && errMsg == "" && !tools.Called() && !tools.Unfinished()
}

// TurnFolder is the last part of a folder, for a notification.
func TurnFolder(dir string) string {
	dir = strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	if dir == "" {
		return ""
	}
	return filepath.Base(filepath.FromSlash(dir))
}
