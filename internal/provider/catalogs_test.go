package provider

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// A gateway that resells several vendors names each catalog; its models
// are looked up in them in order (#17).
func TestSeveralCatalogs(t *testing.T) {
	isolate(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	os.MkdirAll(filepath.Join(cache, "magpie"), 0o755)
	if err := os.WriteFile(catalog.CachePath(), []byte(`{
	  "openai": {"models": {"gpt-5.5": {"id":"gpt-5.5","name":"GPT-5.5","reasoning_options":[{"type":"effort","values":["low","high"]}]}}},
	  "deepseek": {"models": {"deepseek-chat": {"id":"deepseek-chat","name":"DeepSeek V4","reasoning_options":[{"type":"effort","values":["high","max"]}]}}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)

	if err := Save(Provider{ID: "gw", Name: "Gateway", Key: "k", Chat: "https://gw.example/v1", Catalog: "OpenAI,, deepseek openai"}); err != nil {
		t.Fatal(err)
	}
	p, err := Find("gw")
	if err != nil || p.Catalog != "openai, deepseek" {
		t.Fatalf("catalog %q %v", p.Catalog, err)
	}
	names := map[string]string{}
	for _, m := range p.Available() {
		names[m.ID] = m.Name
	}
	if names["gpt-5.5"] != "GPT-5.5" || names["deepseek-chat"] != "DeepSeek V4" {
		t.Fatalf("available %v", names)
	}
	// the vendor's own list, ids prefixed the gateway's way
	live := catalog.Decorate([]catalog.Model{{ID: "deepseek/deepseek-chat"}, {ID: "internal-x"}}, p.Available())
	if live[0].Name != "DeepSeek V4" || len(live[0].Efforts) != 2 || live[1].Efforts != nil {
		t.Fatalf("decorated %+v", live)
	}
}

// Editing a saved preset's endpoints keeps its configured catalogs.
func TestSavedProviderKeepsExplicitCatalog(t *testing.T) {
	providerTestHome(t)
	const first = "https://tokenhub.tencentmaas.com/plan/v3"
	const next = "https://tokenhub-intl.tencentmaas.com/v1"
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"", nil},
		{"relay-plan, relay", []string{"relay-plan", "relay"}},
		{"openrouter, relay", []string{"openrouter", "relay"}},
	} {
		p := Provider{ID: "relay", Name: "Relay", Preset: "tencent-cloud", Chat: first, Key: "k", Catalog: c.value}
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
		saved, err := Find(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		saved.Chat = next
		if err := Save(*saved); err != nil {
			t.Fatal(err)
		}
		saved, err = Find(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Chat != next || !slices.Equal(saved.Catalogs(), c.want) {
			t.Errorf("saved with %q: URL %q, catalogs %v, want %q and %v", c.value, saved.Chat, saved.Catalogs(), next, c.want)
		}
	}
}

// Catalog metadata from another endpoint does not set the model's API.
func TestListedAPIsIgnoresOtherEndpointCatalog(t *testing.T) {
	isolate(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	os.MkdirAll(filepath.Join(cache, "magpie"), 0o755)
	if err := os.WriteFile(catalog.CachePath(), []byte(`{
	  "zenmux": {"models": {"claude-x": {"id":"claude-x","provider":{"npm":"@ai-sdk/anthropic","api":"https://zenmux.ai/api/anthropic/v1"}}}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)

	zm := Provider{ID: "zenmux", Catalog: "zenmux", Chat: "https://zenmux.ai/api/v1", Anthropic: "https://zenmux.ai/api/anthropic"}
	if got := zm.APIs("claude-x"); got != nil {
		t.Errorf("zenmux claude-x: %v", got)
	}
}
