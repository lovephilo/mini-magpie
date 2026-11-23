package usage

import (
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

// GatewayRecordingSource is an original recording identity and its last
// request, before any user-facing client-to-Agent mapping.
type GatewayRecordingSource struct {
	Agent string
	Last  time.Time
	After time.Time
}

// VisibleRecordingSources returns the recording identities that have not
// been hidden, including each identity's own last request time.
func (s GatewaySession) VisibleRecordingSources(visibility sessions.GatewayVisibility) []GatewayRecordingSource {
	var out []GatewayRecordingSource
	s.eachVisibleRecordingSource(visibility, func(agent string, last, after time.Time) bool {
		out = append(out, GatewayRecordingSource{Agent: agent, Last: last, After: after})
		return true
	})
	return out
}

// VisibleRecordingAgents returns only the identities whose recordings can be read.
func (s GatewaySession) VisibleRecordingAgents(visibility sessions.GatewayVisibility) []string {
	var out []string
	s.eachVisibleRecordingSource(visibility, func(agent string, _, _ time.Time) bool {
		out = append(out, agent)
		return true
	})
	return out
}

// VisibleGatewaySources carries the deletion cutoff into recording reads.
func (s GatewaySession) VisibleGatewaySources(visibility sessions.GatewayVisibility) []sessions.GatewaySource {
	var out []sessions.GatewaySource
	s.eachVisibleRecordingSource(visibility, func(agent string, _, after time.Time) bool {
		out = append(out, sessions.GatewaySource{Agent: agent, After: after})
		return true
	})
	return out
}

// HiddenBy reports whether a projected session was deleted. Older trash
// entries may hide the displayed agent; newer ones hide every source client.
func (s GatewaySession) HiddenBy(visibility sessions.GatewayVisibility) bool {
	visible := false
	s.eachVisibleRecordingSource(visibility, func(_ string, _, _ time.Time) bool {
		visible = true
		return false
	})
	return !visible
}

func (s GatewaySession) eachVisibleRecordingSource(visibility sessions.GatewayVisibility, visit func(agent string, last, after time.Time) bool) {
	legacy, hasLegacy := visibility.Legacy(s.Agent, s.ID)
	for _, agent := range s.RecordingAgents() {
		last := s.Last
		if at, ok := s.sourceLast[agent]; ok {
			last = at
		}
		after, deleted := visibility.Deleted(agent, s.ID)
		if hasLegacy && (!deleted || legacy.After(after)) {
			after, deleted = legacy, true
		}
		if deleted && !last.After(after) {
			continue
		}
		if !visit(agent, last, after) {
			return
		}
	}
}
