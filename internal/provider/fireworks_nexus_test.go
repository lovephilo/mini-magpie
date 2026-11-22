package provider

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
)

// An existing Nexus provider uses the saved endpoint for its list. Users
// whose key serves only auto can turn the list off and pick auto themselves.
func TestSavedNexusProviderUsesConfiguredModels(t *testing.T) {
	providerTestHome(t)
	const listed = "accounts/fireworks/models/glm-5p3"
	var asked atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inference/v1/models" {
			http.NotFound(w, r)
			return
		}
		asked.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"object":"list","data":[{"id":"` + listed + `","object":"model"}]}`))
	}))
	defer up.Close()
	p := Provider{ID: "nexus", Preset: "fireworks-nexus", Key: "fixture-key", Chat: up.URL + "/inference/v1"}
	if ms, err := p.ListAll(t.Context()); err != nil || !slices.Equal(modelIDs(ms), []string{listed}) {
		t.Fatalf("ListAll = %v, %v, want the model the endpoint listed", modelIDs(ms), err)
	}
	p.ListOff, p.Models = true, []string{"auto"}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	saved, err := Find(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saved.ListAll(t.Context()); !errors.Is(err, ErrListOff) {
		t.Errorf("ListAll with the list off = %v, want ErrListOff", err)
	}
	if got := modelIDs(saved.Exposed()); !slices.Equal(got, []string{"auto"}) {
		t.Errorf("exposed models %v, want the configured model auto", got)
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("model list asked %d times, want one", n)
	}
}
