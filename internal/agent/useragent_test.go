package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agentplug"
	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Requests use the IDs, aliases and User-Agent prefixes of current agents.
func TestAgentOf(t *testing.T) {
	pluggedHome(t, aiderSrc, `
export const agent = { id: "review-agent", aliases: ["review"], config: "~/.fixture-agent.json", ua: ["fixture-agent"] };
export function connect() { return { enabled: true }; }
`)
	cases := map[string]string{
		"review":                            "review-agent",
		"review-agent":                      "review-agent",
		"fixture-agent/1.0":                 "review-agent",
		"pi-coding-agent/0.1.0":             "pi",
		"aider/0.1.0":                       "aider",
		"curl/8.4.0":                        "curl",
		"FlowDown/647 CFNetwork/1 Darwin/1": "flowdown",
		"Bob/1.0 Darwin/1":                  "bob",
		"DimAgent/0.5.29":                   "dimcode",
		"kimi-code-desktop/1.2.1":           "kimi-code-desktop",
		"cc":                                "cc",
		"qodercli":                          "qodercli",
		"qodercn-cli":                       "qodercn-cli",
		"qoder-cli/1.2":                     "qoder-cli",
		"claude-cli/2.1.314":                "claude-cli",
		"codex_cli_rs/0.160.1":              "codex_cli_rs",
		"acp-extension-codex/0.160.1":       "acp-extension-codex",
		"":                                  "other",
	}
	for ua, want := range cases {
		if got := usage.AgentOf(ua); got != want {
			t.Errorf("%q: got %q want %q", ua, got, want)
		}
	}
}

// A plugin's ID and aliases name its own catalog and recorded sessions.
func TestAgentPluginModelListUsesItsID(t *testing.T) {
	t.Setenv("MAGPIE_NO_ACCOUNTS", "1")
	home := pluggedHome(t, `
export const agent = { id: "cc", name: "Review Agent", aliases: ["fixture"], ua: ["fixture-cli", "cursor-fixture"], config: "~/.review-agent.json" };
export function connect({ gateway }) { return { apiKey: gateway.key }; }
`, `
export const agent = { id: "other-agent", aliases: ["cc"], config: "~/.other-agent.json" };
export function connect() { return { enabled: true }; }
`)
	writeFile(t, filepath.Join(home, ".review-agent.json"), "{}\n")
	a, err := Find("cc")
	if err != nil {
		t.Fatal(err)
	}
	if got := usage.AgentOf("cc"); got != "cc" {
		t.Fatalf("exact plugin ID resolved to %q", got)
	}
	if err := a.Apply("provider", magpieID); err != nil {
		t.Fatal(err)
	}
	token, _ := edit.GetJSON(a.Path, "apiKey")
	if token != gateway.TokenFor("cc") {
		t.Fatalf("the plugin wrote key %q, want %q", token, gateway.TokenFor("cc"))
	}
	for id, hidden := range map[string][]string{
		"cc":     {"deepseek/flash"},
		"claude": {"deepseek/pro"},
		"pi":     {"deepseek/pro", "deepseek/flash"},
	} {
		if err := provider.SetHiddenModels(id, hidden); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(gateway.New().Front())
	t.Cleanup(server.Close)
	assertModels := func(t *testing.T, path, key string, want []string, userAgent ...string) {
		t.Helper()
		r, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+key)
		ua := "fixture-cli/1.0"
		if len(userAgent) > 0 {
			ua = userAgent[0]
		}
		r.Header.Set("User-Agent", ua)
		resp, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: HTTP %d", path, resp.StatusCode)
		}
		var out struct{ Data []struct{ ID string } }
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range out.Data {
			got = append(got, row.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("GET %s with %s: listed %v, want %v", path, key, got, want)
		}
	}
	for _, c := range []struct {
		name, path, token string
		want              []string
	}{
		{"plugin token", "/v1/models", token, []string{"deepseek/pro"}},
		{"plugin path", "/agent/cc/v1/models", gateway.TokenFor("claude"), []string{"deepseek/pro"}},
		{"plugin alias token", "/v1/models", gateway.TokenFor("fixture"), []string{"deepseek/pro"}},
		{"plugin user agent", "/v1/models", gateway.Token, []string{"deepseek/pro"}},
		{"unregistered token", "/v1/models", gateway.TokenFor("claude"), []string{"deepseek/flash"}},
		{"Pi token", "/v1/models", gateway.TokenFor("pi"), nil},
	} {
		t.Run(c.name, func(t *testing.T) { assertModels(t, c.path, c.token, c.want) })
	}
	t.Run("plugin user agent overlaps gateway client", func(t *testing.T) {
		assertModels(t, "/v1/models", gateway.Token, []string{"deepseek/pro"}, "cursor-fixture/1.0")
	})

	t.Run("recorded sessions and usage", func(t *testing.T) {
		at := time.Now()
		usage.Append(usage.Record{Time: at, Agent: "cc", Session: "thread", Provider: "deepseek", Model: "pro", Input: 3, Status: 200})
		usage.Append(usage.Record{Time: at, Agent: "fixture", Session: "thread", Provider: "deepseek", Model: "flash", Input: 5, Status: 200})
		usage.Append(usage.Record{Time: at, Agent: "claude-code", Session: "thread", Provider: "deepseek", Model: "flash", Input: 7, Status: 200})
		for id, input := range map[string]int{"cc": 8, "claude-code": 7} {
			if session, ok := usage.GatewaySessionByID(id, "thread", nil); !ok || session.Agent != id || session.Input != input {
				t.Errorf("session for %s: got %s with %d input tokens, want %d", id, session.Agent, session.Input, input)
			}
		}
		var ids []string
		for _, row := range usage.Summarize(usage.All).Agents {
			ids = append(ids, row.ID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, []string{"cc", "claude-code"}) {
			t.Errorf("agents in usage summary: %v, want [cc claude-code]", ids)
		}
	})

	if err := plugin.SetOff(a.Plugin, true); err != nil {
		t.Fatal(err)
	}
	agentplug.Reload()
	if got := usage.AgentOf("fixture"); got != "fixture" || usage.IsAgent(got) {
		t.Errorf("disabled plugin alias resolved to %q", got)
	}
}

// Every registered agent’s gateway key names it in usage.
func TestEveryAgentNamedByItsKey(t *testing.T) {
	pluggedHome(t, aiderSrc)
	seen := map[string]bool{}
	for _, a := range Clients() {
		seen[a.ID] = true
		if got := usage.AgentOf(a.ID); got != a.ID {
			t.Errorf("%s's key names %q", a.ID, got)
		}
	}
	for _, id := range []string{"pi", "aider"} {
		if !seen[id] {
			t.Errorf("%s isn't among the agents usage knows", id)
		}
	}
}
