package gateway

import (
	"testing"
)

func TestHasTools(t *testing.T) {
	for body, want := range map[string]bool{
		`{"model":"x"}`:                         false,
		`{"model":"x","tools":[]}`:              false,
		`{"model":"x","tools":[{"name":"a"}]}`:  true,
		`{"system":"no \"tools\" here"}`:        false,
		`{"tools":[{"type":"function"}],"x":1}`: true,
	} {
		if hasTools([]byte(body)) != want {
			t.Errorf("hasTools(%s) = %v", body, !want)
		}
	}
}

// Claude Code 2.1.321 sends WebSearch as a request of its own, with
// thinking off and the server search tool forced by name.
