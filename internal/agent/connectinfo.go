package agent

import "time"

// Source is what an agent not connected to magpie runs on now; "" when unknown.
func (a *Agent) Source() string { return "" }

// StaleCopy is a copy of an agent still running on the list it started
// with: what kind of copy it is and when it started.
type StaleCopy struct {
	Kind   string    `json:"kind,omitempty"`
	App    string    `json:"app,omitempty"`
	Bundle string    `json:"bundle,omitempty"`
	Since  time.Time `json:"since"`
}

// StaleCopies returns nil because mini-magpie has no built-in agents that
// keep stale startup snapshots.
func (a *Agent) StaleCopies() []StaleCopy { return nil }
