package agent

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Pi keeps a manually authored magpie provider until connected. Its
// catalog follows provider changes once magpie manages it.
func TestCatalogSyncLeavesAHandWrittenMagpieBlock(t *testing.T) {
	syncHome(t)
	a := mustFind(t, "pi")
	models := filepath.Join(a.Dir, "models.json")
	const own = `{"providers":{"magpie":{"baseUrl":"http://127.0.0.1:3425/v1","api":"openai-completions","models":[{"id":"relay/glm-4.6"}]}}}`
	writeFile(t, models, own)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-x"}`)
	if err := provider.Save(provider.Provider{ID: "added", Name: "Added", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m2"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	if got := readFile(models); got != own {
		t.Errorf("Pi's own provider changed:\n%s", got)
	}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "later", Name: "Later", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m3"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	if got := readFile(models); !strings.Contains(got, `"later/m3"`) || !strings.Contains(got, `"added/m2"`) {
		t.Errorf("connected Pi's catalog was not refreshed:\n%s", got)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, models, own)
	SyncCatalog()
	if got := readFile(models); got != own {
		t.Errorf("after disconnect, Pi's own provider changed:\n%s", got)
	}
}

// The startup catalog refresh only writes a list-only adapter when wired.
func TestPiListOnlyReadsConnected(t *testing.T) {
	syncHome(t)
	a := mustFind(t, "pi")
	if !a.ListOnly {
		t.Fatal("Pi must opt into catalog sync while connected")
	}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() {
		t.Fatal("a connected Pi must be visible to the catalog sync")
	}
}
