package davsync

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/backup"
	"github.com/lovephilo/mini-magpie/internal/library"
)

// #6685: a Library plugin travels with its files. The receiving Library
// rebuilds the hook with its own plugin folder, and a deletion there
// removes the plugin and its parts on the original computer.
func TestSyncLibraryPlugins(t *testing.T) {
	fake := &fakeDAV{files: map[string][]byte{}, etags: map[string]string{}, dirs: map[string]bool{"/dav": true}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx := context.Background()
	cfg := Config{URL: srv.URL + "/dav/", User: "me", Password: "pw", Passphrase: "correct horse", Keys: true, Agents: true}
	now := func(t *testing.T) {
		t.Helper()
		if err := Now(ctx); err != nil {
			t.Fatal(err)
		}
		if v := Status(); v.Error != "" {
			t.Fatalf("sync: %+v", v)
		}
	}
	a, b := newComputer(t), newComputer(t)
	a.use(t)
	const script = "#!/bin/sh\n"
	want := library.CarriedPlugin{
		Name: "kit", Version: "1.0.0", Source: filepath.Join(string(a), "work", "kit"), Agents: []string{"claude"},
		Files: map[string][]byte{
			".claude-plugin/plugin.json": []byte(`{"name":"kit","version":"1.0.0"}`),
			"hooks/hooks.json":           []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"${CLAUDE_PLUGIN_ROOT}/bin/done"}]}]}}`),
			"bin/done":                   []byte(script),
		},
	}
	plugins := []*library.CarriedPlugin{&want}
	if r, err := library.Put(&library.Bundle{Plugins: &plugins}); err != nil || len(r.Problems) != 0 {
		t.Fatalf("restore historical plugin: %+v %v", r, err)
	}
	aDir := filepath.Join(library.Dir(), "plugins", want.Name)
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)

	b.use(t)
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now(t)
	v, err := library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	bDir := filepath.Join(library.Dir(), "plugins", want.Name)
	if p := v.Plugins; len(p) != 1 || p[0].Name != want.Name || p[0].Version != want.Version ||
		p[0].Source != want.Source || p[0].Dir != bDir || !slices.Equal(p[0].Agents, want.Agents) {
		t.Fatalf("b's plugins: %+v", p)
	}
	// Keep the slash suffix from the plugin's own hook command.
	if h := v.Hooks; len(h) != 1 || h[0].Bundle != want.Name || h[0].Command != bDir+"/bin/done" {
		t.Fatalf("b's Library hook does not name its plugin folder %s: %+v", bDir, h)
	}
	if raw, err := os.ReadFile(filepath.Join(bDir, "bin", "done")); err != nil || string(raw) != script {
		t.Fatalf("b's plugin script: %q, %v", raw, err)
	}
	puts := fake.puts
	now(t)
	if fake.puts != puts {
		t.Fatalf("b pushed back the plugin it brought in (%d puts)", fake.puts-puts)
	}

	if _, err := library.RemovePlugin(want.Name); err != nil {
		t.Fatal(err)
	}
	now(t)
	a.use(t)
	now(t)
	v, err = library.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Plugins) != 0 || len(v.Hooks) != 0 {
		t.Errorf("the plugin or hook stays on a after b removed it: %+v %+v", v.Plugins, v.Hooks)
	}
	if _, err := os.Stat(aDir); !os.IsNotExist(err) {
		t.Errorf("a's plugin folder was not removed: %v", err)
	}
}

// A library with no plugins hashes as it did before they were carried, so
// a magpie that starts carrying them doesn't see a change to sync.
func TestNoPluginsHashAsBefore(t *testing.T) {
	none := []*library.CarriedPlugin{}
	with := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}, Plugins: &none}}
	before := backup.Bundle{Library: &library.Bundle{MCP: []*library.Server{}, Skills: []*library.CarriedSkill{}}}
	if hashes(with)["library"] != hashes(before)["library"] {
		t.Error("an empty list of plugins changed the library's hash")
	}
	one := []*library.CarriedPlugin{{Name: "kit", Source: "https://github.com/acme/kit", Agents: []string{"claude"}}}
	with.Library.Plugins = &one
	if hashes(with)["library"] == hashes(before)["library"] {
		t.Error("a plugin didn't change the library's hash")
	}
	items := itemsOf(with, "library")
	if it, ok := items["plugin\x00kit"]; !ok || it.Name != "kit" {
		t.Errorf("the plugin as the preview lists it: %+v", items)
	}
}
