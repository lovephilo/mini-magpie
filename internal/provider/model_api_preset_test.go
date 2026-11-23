package provider

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// A preset's model (OpenCode Go's deepseek-v4.1-flash, which answers on
// Responses as well as chat) and a subscription's can be asked on one API
// the user picks, as a custom provider's can (01huadalang on Discord); Auto
// is what the vendor's list says.
func TestPresetAndSubscriptionModelAPI(t *testing.T) {
	detectHome(t)
	p, err := FromPreset("opencode-go")
	if err != nil {
		t.Fatal(err)
	}
	p.Key, p.Models = "k", []string{"deepseek-v4.1-flash", "minimax-m3"}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := SetModelAPI("opencode-go/deepseek-v4.1-flash", "responses"); err != nil {
		t.Fatal(err)
	}
	got, _ := Find("opencode-go")
	p = *got
	if apis := p.APIs("deepseek-v4.1-flash"); !slices.Equal(apis, []Protocol{Responses}) {
		t.Fatalf("apis %v", apis)
	}
	if n := p.Native("deepseek-v4.1-flash"); n != Responses {
		t.Fatalf("native %s", n)
	}
	if apis := p.ListedAPIs("deepseek-v4.1-flash"); slices.Equal(apis, []Protocol{Responses}) {
		t.Fatalf("the user's pick taken for the vendor's: %v", apis)
	}
	// a subscription with more than one API: the pick is honoured too
	sub := Provider{ID: "copilot", Name: "Copilot", Account: &Account{Agent: "copilot", User: "u"},
		Chat: "https://api.example.com", Responses: "https://api.example.com", Anthropic: "https://api.example.com"}
	s := settings.Load()
	s.ModelAPIs = map[string]string{"copilot/gpt-9": "chat"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if got, ok := sub.ModelAPI("gpt-9"); !ok || got != Chat {
		t.Fatalf("subscription ModelAPI %v %v", got, ok)
	}
	if apis := sub.APIs("gpt-9"); !slices.Equal(apis, []Protocol{Chat}) {
		t.Fatalf("subscription apis %v", apis)
	}
	// one with a single API has nothing to pick
	one := Provider{ID: "codex", Account: &Account{Agent: "codex"}, Responses: "https://chatgpt.example.com"}
	s.ModelAPIs = map[string]string{"codex/gpt-9": "chat"}
	settings.Save(s)
	if _, ok := one.ModelAPI("gpt-9"); ok {
		t.Fatal("a single-API subscription took a pick")
	}
}
