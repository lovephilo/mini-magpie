package agent

import (
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// listsSandbox is a HOME of its own with one provider of two models.
func listsSandbox(t *testing.T) (home, cfg string) {
	t.Helper()
	home = t.TempDir()
	cfg = filepath.Join(home, ".config")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := provider.Save(provider.Provider{ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1", Key: "k", Models: []string{"pro", "flash"}}); err != nil {
		t.Fatal(err)
	}
	return home, cfg
}

// A built-in that offers magpie's models must let the user pick which
// ones it receives, through its model options or a ListsModels picker.
func TestEveryPickerOfMagpiesModelsCanBeNarrowed(t *testing.T) {
	home, _ := listsSandbox(t)
	for _, a := range builtins(home) {
		vals := a.Values()
		refs, magpie := false, false
		for _, f := range a.Fields {
			if f.Options == nil {
				continue
			}
			for _, o := range f.Options(vals) {
				refs = refs || o.Ref != ""
				magpie = magpie || o.Value == magpieID
			}
		}
		if magpie && !refs && !a.ListsModels {
			t.Errorf("%s offers magpie's models without a way to narrow them", a.ID)
		}
	}
}
