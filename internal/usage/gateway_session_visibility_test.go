package usage

import (
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestGatewaySessionHiddenBySources(t *testing.T) {
	at := time.Now()
	for _, tc := range []struct {
		name    string
		sources []string
		hidden  map[string]bool
		legacy  map[string]bool
		want    bool
	}{
		{"visible", []string{"client-a", "client-b"}, nil, nil, false},
		{"one source hidden", []string{"client-a", "client-b"}, map[string]bool{"client-a": true}, nil, false},
		{"displayed source hidden, another visible", []string{"client-a", "pi"}, map[string]bool{"pi": true}, nil, false},
		{"all sources hidden", []string{"client-a", "client-b"}, map[string]bool{"client-a": true, "client-b": true}, nil, true},
		{"old displayed marker", []string{"client-a"}, map[string]bool{"pi": true}, map[string]bool{"pi": true}, true},
		{"old marker and displayed source", []string{"client-a", "pi"}, map[string]bool{"pi": true}, map[string]bool{"pi": true}, true},
		{"unmapped session", nil, map[string]bool{"pi": true}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := GatewaySession{Agent: "pi", ID: "thread", Last: at, Sources: tc.sources}
			hidden := func(agent, id string) (time.Time, bool) {
				return at, id == s.ID && tc.hidden[agent]
			}
			legacy := func(agent, id string) (time.Time, bool) {
				return at, id == s.ID && tc.legacy[agent]
			}
			got := s.HiddenBy(sessions.GatewayVisibility{Deleted: hidden, Legacy: legacy})
			if got != tc.want {
				t.Fatalf("hidden = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGatewaySessionHiddenByEachSourceLastRequest(t *testing.T) {
	now := time.Now()
	first := now.Add(-time.Minute)
	s := GatewaySession{
		Agent:      "pi",
		ID:         "thread",
		Last:       now,
		Sources:    []string{"client-a", "client-b"},
		sourceLast: map[string]time.Time{"client-a": first, "client-b": now},
	}
	deletions := map[string]time.Time{"client-a": first, "client-b": now}
	hidden := func(agent, _ string) (time.Time, bool) {
		at, ok := deletions[agent]
		return at, ok
	}
	visibility := sessions.GatewayVisibility{Deleted: hidden, Legacy: func(string, string) (time.Time, bool) { return time.Time{}, false }}
	if !s.HiddenBy(visibility) {
		t.Fatal("separately deleted sources should stay hidden when combined")
	}
	if got := s.VisibleRecordingSources(visibility); len(got) != 0 {
		t.Fatalf("hidden sources were exposed: %+v", got)
	}
	s.sourceLast["client-a"] = first.Add(time.Nanosecond)
	if s.HiddenBy(visibility) {
		t.Fatal("a new request must make the combined session visible")
	}
	if got := s.VisibleRecordingSources(visibility); len(got) != 1 || got[0].Agent != "client-a" || !got[0].Last.Equal(first.Add(time.Nanosecond)) || !got[0].After.Equal(first) {
		t.Fatalf("wrong visible source or last request: %+v", got)
	}
}
