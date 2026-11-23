package gui

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Both Pi and an installed plugin explain why a model picker omits a
// routing group. Only a group hidden by model picks can be added back.
func TestModelFieldSaysWhichGroupsItLacks(t *testing.T) {
	home := sandboxHome(t)
	testModelAgent(t, home)
	for _, p := range []provider.Provider{
		{ID: "deepseek-agents", Name: "DeepSeek-Agents", Key: "k", Chat: "https://api.deepseek.com/v1", Anthropic: "https://api.deepseek.com/anthropic",
			Models: []string{"deepseek-v4.1-flash", "deepseek-v4-pro"}},
		{ID: "xai", Name: "xAI", Preset: "xai", Chat: "https://api.x.ai/v1", Responses: "https://api.x.ai/v1", Anthropic: "https://api.x.ai", Key: "k", Models: []string{"grok-5"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, g := range []provider.Group{
		{ID: "x-grok-agent", Name: "X-Grok-Agent", Members: []string{"xai/grok-5"}},
		{ID: "deepseek-api-agents", Name: "DeepSeek-API-Agents", Members: []string{"deepseek-agents/deepseek-v4.1-flash"}},
		{ID: "open-chatgpt", Name: "Open-ChatGPT", Members: []string{"xai/grok-5"}},
	} {
		if err := provider.SaveGroup(g); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SwitchGroup("open-chatgpt", false); err != nil {
		t.Fatal(err)
	}
	// Pi shows only the picks it had before the DeepSeek group was added.
	if err := provider.SetOnlyPicked("pi", true); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetPickedModels("pi", []string{"group/x-grok-agent", "xai/grok-5"}); err != nil {
		t.Fatal(err)
	}
	unserved := func(id string) map[string]unservedJSON {
		t.Helper()
		a, err := agent.Find(id)
		if err != nil {
			t.Fatal(err)
		}
		fs := agentFields(a, a.Values())
		if len(fs) == 0 {
			t.Fatalf("%s has no fields", id)
		}
		out := map[string]unservedJSON{}
		for _, u := range fs[0].Unserved {
			out[u.Ref] = u
		}
		return out
	}
	piReasons := unserved("pi")
	if u := piReasons["group/deepseek-api-agents"]; u.Value != "magpie/group/deepseek-api-agents" || u.Why != provider.WhyGroupNotPicked || !u.Pick {
		t.Errorf("Pi's DeepSeek-API-Agents: %+v", u)
	}
	if u := piReasons["group/open-chatgpt"]; u.Value != "magpie/group/open-chatgpt" || u.Why != provider.WhyGroupOff || u.Pick {
		t.Errorf("Pi's Open-ChatGPT: %+v", u)
	}
	if _, ok := piReasons["group/x-grok-agent"]; ok {
		t.Error("Pi's picker offers X-Grok-Agent, yet says it lacks it")
	}
	other := unserved("fixture")
	if u := other["group/open-chatgpt"]; u.Value != "magpie/group/open-chatgpt" || u.Why != provider.WhyGroupOff {
		t.Errorf("plugin's Open-ChatGPT: %+v", u)
	}
	if _, ok := other["group/deepseek-api-agents"]; ok {
		t.Error("plugin offers DeepSeek-API-Agents, yet says it lacks the group")
	}
}
