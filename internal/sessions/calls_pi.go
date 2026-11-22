package sessions

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"time"
)

// Pi records a model call as an assistant entry with its provider, model and
// token counts. Usage entries, compactions, branch summaries and tool results
// may also record model work. A fork's inherited entries belong to its parent.
// The gateway records calls made through Pi's magpie provider, once named dial.

func piGateway(provider string) bool { return provider == "magpie" || provider == "dial" }

type piCallLine struct {
	Type      string   `json:"type"`
	ID        string   `json:"id"`
	Timestamp string   `json:"timestamp"`
	Cwd       string   `json:"cwd"` // session
	Parent    string   `json:"parentSession"`
	Provider  string   `json:"provider"` // model_change, usage
	ModelID   string   `json:"modelId"`  // model_change
	Model     string   `json:"model"`    // usage
	Usage     *piUsage `json:"usage"`
	Message   *struct {
		Role       string        `json:"role"`
		Provider   string        `json:"provider"`
		Model      string        `json:"model"`
		Usage      *piUsage      `json:"usage"`
		DurationMs float64       `json:"durationMs"` // Pi's
		TTFT       float64       `json:"ttft"`
		Details    *piSubResults `json:"details"` // toolResult
	} `json:"message"`
}

// piCarry is what a Pi session file's lines have said so far that a
// later line's call is read with: the header's cwd and, for a fork, when it
// began (what was written before is its parent's), and the provider and
// model in use. Pi only append to the file, a line an entry, so a
// file that grew is read on from where the last read left off with it
// (readCalls).
type piCarry struct {
	Header          bool
	Cwd             string
	Since           time.Time
	Provider, Model string
	SourceSession   string
}

// piCallsBegin starts a session file read from its start.
func piCallsBegin(st *callFile, f file) {
	st.Session = strings.TrimPrefix(f.key, f.agent+":")
	st.Pi = &piCarry{}
}

// readPiCallLine reads one line of a Pi session file.
func readPiCallLine(st *callFile, b []byte) {
	if len(b) == 0 || len(b) > maxLine || !(bytes.Contains(b, piUsed) || bytes.Contains(b, piHeader) || bytes.Contains(b, piModel)) {
		return
	}
	var l piCallLine
	if json.Unmarshal(b, &l) != nil {
		return
	}
	p := st.Pi
	switch l.Type {
	case "session":
		if !p.Header {
			p.Header, p.Cwd = true, l.Cwd
			if l.ID != st.Session {
				p.SourceSession = l.ID
			}
			if l.Parent != "" {
				p.Since, _ = time.Parse(time.RFC3339Nano, l.Timestamp)
			}
		}
	case "model_change":
		if l.ModelID != "" {
			p.Provider, p.Model = l.Provider, l.ModelID
		}
	case "message":
		if m := l.Message; m != nil && m.Role == "assistant" && m.Model != "" {
			p.Provider, p.Model = m.Provider, m.Model
		}
	}
	if c, ok := piCall(st, st.Agent, l, p.Provider, p.Model); ok && !c.Time.Before(p.Since) {
		c.Cwd = st.str(p.Cwd)
		st.Calls = append(st.Calls, c)
	}
}

// piCall is an entry as a call, on the provider and model in use for the
// usage that names none.
func piCall(st *callFile, agent string, l piCallLine, provider, model string) (Call, bool) {
	var u *piUsage
	var millis, ttft int64
	switch l.Type {
	case "message":
		m := l.Message
		if m == nil {
			return Call{}, false
		}
		u = m.Usage
		// a pi-subagents result's: its subagents' own files hold the calls
		if m.Role != "assistant" && piSubagentsRead(st.Session, m.Details) {
			return Call{}, false
		}
		if m.Role == "assistant" {
			provider, model = m.Provider, m.Model
			millis = int64(math.Round(m.DurationMs))
			ttft = int64(math.Round(m.TTFT))
		}
	case "usage":
		u, provider, model = l.Usage, l.Provider, l.Model
	case "compaction", "branch_summary":
		u = l.Usage
	default:
		return Call{}, false
	}
	if u == nil || model == "" || piGateway(provider) {
		return Call{}, false
	}
	if u.Input < 0 || u.Output < 0 || u.CacheRead < 0 || u.CacheWrite < 0 {
		return Call{}, false
	}
	// the entry's time: when the call ended, as a call's Time is
	at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
	if at.IsZero() {
		return Call{}, false
	}
	c := Call{
		Agent:         agent,
		Time:          at,
		Session:       st.Session,
		SourceSession: st.str(st.Pi.SourceSession),
		Model:         st.str(model),
		Upstream:      st.str(provider),
		Tokens:        u.tokens(),
		Millis:        max(millis, 0),
		TTFT:          max(ttft, 0),
	}
	if c.Tokens.zero() {
		return Call{}, false
	}
	if l.ID != "" {
		c.Msg = st.str(agent + ":" + l.ID + ":" + l.Timestamp)
	}
	return c, true
}
