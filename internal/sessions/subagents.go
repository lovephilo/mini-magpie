package sessions

import (
	"errors"
	"time"
)

// Subagent is a conversation a session's agent started inside it.
type Subagent struct {
	ID     string    `json:"id"`
	Title  string    `json:"title,omitempty"`
	Kind   string    `json:"kind,omitempty"`
	Parent string    `json:"parent,omitempty"`
	Start  time.Time `json:"start,omitzero"`
	Last   time.Time `json:"last,omitzero"`
	Path   string    `json:"-"`
}

// ErrNoSubagent is a subagent the session doesn't have.
var ErrNoSubagent = errors.New("no such subagent in this session")

// SubagentTranscript reads a subagent's conversation from its file.
func SubagentTranscript(s Session, id string) (Transcript, error) {
	if !Reads(s.Agent) {
		return Transcript{Parts: []Part{}}, ErrNotRead
	}
	for _, sa := range s.Subagents {
		if sa.ID != id {
			continue
		}
		return TranscriptOf(Session{Agent: s.Agent, ID: id, Path: sa.Path})
	}
	return Transcript{Parts: []Part{}}, ErrNoSubagent
}
