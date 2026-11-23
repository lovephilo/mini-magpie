package agent

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// An agent whose only models through magpie are routing groups is
// connected on the first of them.
func TestConnectOnARoutingGroupAlone(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "aaa", Name: "AAA", Chat: "https://a.example/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "folia-1", Name: "folia-1", Members: []string{"aaa/m1"}}); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	s.HiddenModels = map[string][]string{"pi": {"aaa/m1", "relay/glm-4.6"}}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{}`)
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if m := a.Values()["model"]; m != "magpie/group/folia-1" {
		t.Fatalf("connected on %q:\n%s", m, readFile(a.Path))
	}
}
