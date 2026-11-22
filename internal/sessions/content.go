package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Part is one thing said in a call.
type Part struct {
	Role  string `json:"role"`
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Text  string `json:"text"`
	Cut   int    `json:"cut,omitempty"`
	Model string `json:"model,omitempty"`
}

// Content is what a call was given and what it said, in the order of the file.
type Content struct {
	Input  []Part `json:"input"`
	Output []Part `json:"output"`
	Cut    bool   `json:"cut,omitempty"`
}

const partMax = 8000

var errNoPlace = errors.New("the call has no place in a file")

func keep(p Part) (Part, bool) {
	p.Text = strings.TrimSpace(p.Text)
	if p.Text == "" {
		return p, false
	}
	if n := utf8.RuneCountInString(p.Text); n > partMax {
		r := []rune(p.Text)
		p.Text, p.Cut = string(r[:partMax]), p.Cut+n-partMax
	}
	return p, true
}

// ContentOf reads what was said in a call from its file.
func ContentOf(c Call) (Content, error) {
	if !Reads(c.Agent) {
		return Content{Input: []Part{}, Output: []Part{}}, ErrNotRead
	}
	return Content{Input: []Part{}, Output: []Part{}}, errNoPlace
}

// FindCall is the call of a session made between two times that ended nearest at.
func FindCall(session string, from, to, at time.Time) (Call, bool) {
	if session == "" {
		return Call{}, false
	}
	var best Call
	found := false
	dist := func(t time.Time) time.Duration { return max(t.Sub(at), at.Sub(t)) }
	for _, c := range callsFor(from.Add(-time.Minute), session) {
		if c.Session == session && !c.Time.Before(from) && !c.Time.After(to) && (!found || dist(c.Time) < dist(best.Time)) {
			best, found = c, true
		}
	}
	return best, found
}

func textPart(role, text string) Part {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "<") || strings.HasPrefix(t, "# AGENTS.md") {
		return Part{Role: role, Kind: "context", Text: text}
	}
	return Part{Role: role, Kind: "text", Text: text}
}

func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return string(raw)
	}
	var out []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			out = append(out, b.Text)
		case "image":
			out = append(out, "[image]")
		}
	}
	return strings.Join(out, "\n")
}

func pretty(raw json.RawMessage) string {
	if len(raw) == 0 || len(raw) > 4000 {
		return string(raw)
	}
	var b bytes.Buffer
	if json.Indent(&b, raw, "", "  ") != nil {
		return string(raw)
	}
	return b.String()
}
