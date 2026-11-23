package gui

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
)

func TestPluginServesItsProviders(t *testing.T) {
	two := []plugin.Provider{{ID: "letsmagic", Name: "超级麦吉"}, {ID: "magicrew", Name: "MagiCrew"}}
	for _, c := range []struct {
		name string
		ps   []plugin.Provider
		want []string
	}{
		{"two sites", two, []string{"超级麦吉", "MagiCrew"}},
		{"one provider", two[:1], nil},
		{"none", nil, nil},
		{"same name twice", []plugin.Provider{{ID: "a", Name: "Magic"}, {ID: "b", Name: "magic "}}, nil},
		{"a nameless one by its id", []plugin.Provider{{ID: "a", Name: "A"}, {ID: "b"}}, []string{"A", "b"}},
	} {
		if got := pluginProviderNames(c.ps); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
