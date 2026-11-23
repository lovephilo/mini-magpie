package gateway

import (
	"net/http"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A Copilot plugin declares each model's APIs. Its first declared API is
// preferred for translation, and an API that refused it is skipped.
func TestCopilotPluginUsableOrder(t *testing.T) {
	t.Setenv("FAKE_ALSO", "1")
	pid := besideFake(t, "github-copilot", http.NotFoundHandler())
	p, err := provider.Find(pid)
	if err != nil {
		t.Fatal(err)
	}
	pp, ok := provider.PluginOf(pid)
	if !ok {
		t.Fatalf("no plugin for %s", pid)
	}
	pp.Models = append(pp.Models,
		plugin.Model{ID: "gpt-6-sol", NPM: "@ai-sdk/github-copilot"},
		plugin.Model{ID: "gpt-5-mini", NPM: "@ai-sdk/github-copilot"})
	plugin.UseCached([]plugin.Provider{pp})
	t.Cleanup(func() { plugin.UseCached(nil) })
	s := New()
	for _, tc := range []struct {
		model string
		want  []provider.Protocol
	}{
		{"gpt-6-sol", []provider.Protocol{provider.Responses}},
		{"gpt-5-mini", []provider.Protocol{provider.Chat}},
		{"fake-resp", []provider.Protocol{provider.Responses}},
		{"fake-1", []provider.Protocol{provider.Chat}},
		{"fake-also", []provider.Protocol{provider.Chat, provider.Responses, provider.Anthropic}},
	} {
		if got := s.usable(*p, tc.model); !slices.Equal(got, tc.want) {
			t.Errorf("usable(%s) = %v, want %v", tc.model, got, tc.want)
		}
	}
	s.markUnfit(pid, "fake-also", provider.Chat)
	if got := s.usable(*p, "fake-also"); !slices.Equal(got, []provider.Protocol{provider.Responses, provider.Anthropic}) {
		t.Errorf("after Chat refused it: %v", got)
	}
}
