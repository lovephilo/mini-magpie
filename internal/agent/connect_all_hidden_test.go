package agent

import (
	"errors"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// If the sole model chosen for Pi goes offline, Connect reports that its
// list is empty. The same choice works when the provider returns.
func TestConnectWithEveryModelTakenOut(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "gem", Name: "Gem", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"gemini-3.8-flash"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.SetModelLists(map[string]provider.ModelList{"pi": {Only: true, Picked: []string{"gem/gemini-3.8-flash"}}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetOff("gem", true); err != nil {
		t.Fatal(err)
	}
	_, err := pi(home).ConnectHow()
	var ah *AllHiddenError
	if !errors.As(err, &ah) || ah.Agent != "Pi" || !strings.Contains(err.Error(), "Model list › Pick") {
		t.Fatalf("%v", err)
	}
	var nm *NoModelsError
	if errors.As(err, &nm) {
		t.Fatalf("said there are no models: %v", err)
	}
	// the provider on again, its picked model is there to connect to
	if err := provider.SetOff("gem", false); err != nil {
		t.Fatal(err)
	}
	if _, err := pi(home).ConnectHow(); err != nil {
		t.Fatalf("with the picked model's provider on: %v", err)
	}
}
