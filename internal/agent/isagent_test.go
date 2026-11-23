package agent

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/usage"
)

// The gateway takes a client that is no agent magpie knows, with the plain
// token, for a script Claude Code started (tbxark on X); every agent's own
// User-Agent must still read as an agent, and a script's must not.
func TestIsAgentByUserAgent(t *testing.T) {
	pluggedHome(t, aiderSrc)
	for _, a := range Clients() {
		if !usage.IsAgent(a.ID) {
			t.Errorf("%s isn't an agent", a.ID)
		}
	}
	for ua, want := range map[string]string{"pi-coding-agent/0.1.0": "pi", "aider/0.1.0": "aider"} {
		if got := usage.AgentOf(ua); got != want || !usage.IsAgent(got) {
			t.Errorf("%q reads as %q, want agent %q", ua, got, want)
		}
	}
	for _, ua := range []string{"Python-urllib/3.12", "anthropic-python/0.75.0", ""} {
		if got := usage.AgentOf(ua); usage.IsAgent(got) {
			t.Errorf("%q reads as the agent %q", ua, got)
		}
	}
}
