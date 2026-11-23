package provider

import (
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestManagesLoginsForBuiltInAndPlugins(t *testing.T) {
	claudeHome(t)
	writeFile(t, filepath.Join(settings.Dir(), "plugins.json"), map[string]any{
		"plugins": []map[string]any{{"spec": "fakeco-plugin"}, {"spec": "anthropic-plugin"}},
	})
	plugin.UseCached([]plugin.Provider{{ID: "fakeco", Spec: "fakeco-plugin"}, {ID: "anthropic", Spec: "anthropic-plugin"}})
	t.Cleanup(func() { plugin.UseCached(nil) })

	for _, tc := range []struct {
		id   string
		want bool
	}{
		{"codex", true},
		{"fakeco", true},
		{"plugin:fakeco", true},
		{"anthropic-plugin", true},
		{"plugin:anthropic", true},
		{"anthropic", false},
		{"claude", false},
		{"copilot", false},
		{"unknown", false},
	} {
		if got := ManagesLogins(tc.id); got != tc.want {
			t.Errorf("ManagesLogins(%q) = %t, want %t", tc.id, got, tc.want)
		}
	}
}
