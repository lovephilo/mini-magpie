package agent

import (
	"strconv"
	"strings"
	"time"
)

// Source is what an agent not connected to magpie runs on now; "" when unknown.
func (a *Agent) Source() string { return "" }

// FailoverSaid is, for an agent not connected whose requests still go
// through magpie for account failover alone (FailingOver), what the CLI
// and the TUI say of it. "" when it doesn't.
func (a *Agent) FailoverSaid() string {
	if a.FailingOver == nil || !a.FailingOver() {
		return ""
	}
	return "not connected · goes through magpie only to fail over to your other ChatGPT accounts; tick Only switch Codex's sign-in under Providers › Codex (magpie accounts switch-only codex on), or switch them off, to stop it"
}

// runningProc is a process found for an agent: how long it has run, and
// its command line.
type runningProc struct {
	up  time.Duration
	cmd string
}

// running lists the processes a pgrep -f pattern matches. A var so tests
// can say.
var running = listRunning

// Stale is how many copies of the agent are running that started before
// magpie last changed what it reads at start.
func (a *Agent) Stale() int { return len(a.StaleCopies()) }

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

// elapsed reads ps's etime, [[dd-]hh:]mm:ss.
func elapsed(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	var days int
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	secs := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		secs = secs*60 + n
	}
	return time.Duration(days)*24*time.Hour + time.Duration(secs)*time.Second, true
}
