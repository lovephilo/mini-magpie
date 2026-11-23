package gui

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestChatGPTAccountLabelIsIndependentOfAgentPlugin(t *testing.T) {
	sandboxHome(t)
	installAgentFixture(t, `
export const agent = { id: "codex", name: "Fixture Agent", config: "~/.fixture-agent.json", model: "model" };
export function connect({ gateway }) { return { baseURL: gateway.v1 }; }
`)
	p := provider.Provider{ID: "codex-a", Name: "Codex A", Account: &provider.Account{Agent: "codex", User: "a"}}
	if name, icon := accountLabel(p); name != "ChatGPT" || icon != "openai" {
		t.Fatalf("ChatGPT account: got %q, %q", name, icon)
	}
}
