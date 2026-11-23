package provider

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
)

// A plugin can declare the public upstream host used for its requests.
// Plain providers and plugins using local helpers use their own host.
func TestPluginVendor(t *testing.T) {
	on := func(api string) Provider {
		p := PluginForTest("plugin-vibe", "vibe")
		p.Account.plugin = &plugin.Provider{ID: "vibe", API: api}
		return p
	}
	for _, c := range []struct {
		name, api, host string
	}{
		{"mistral", "https://api.mistral.ai/v1", "api.mistral.ai"},
		{"deepseek", "https://api.deepseek.com/v1", "api.deepseek.com"},
		{"openrouter", "https://openrouter.ai/api/v1", "openrouter.ai"},
		{"other public host", "https://vibe.example.com/v1", "vibe.example.com"},
		{"no api", "", ""},
		{"localhost", "http://localhost:11434/v1", ""},
		{"loopback", "http://127.0.0.1:8080/v1", ""},
		{"lan", "http://192.168.1.4:8080/v1", ""},
		{"dot local", "http://box.local:8080/v1", ""},
	} {
		p := on(c.api)
		want := c.host
		if want == "" {
			want = p.Host()
		}
		if got := p.VendorHost(); got != want {
			t.Errorf("%s: VendorHost = %q, want %q", c.name, got, want)
		}
	}
	plain := Provider{ID: "mistral", Preset: "mistral"}
	if plain.VendorHost() != plain.Host() {
		t.Errorf("VendorHost = %q, want %q", plain.VendorHost(), plain.Host())
	}
}
