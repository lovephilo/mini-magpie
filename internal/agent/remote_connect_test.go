package agent

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// With the Remote magpie's switch on (off by default), Pi installed here
// that the remote has connected is connected on the follow loop, on the
// remote's pick; one the remote hasn't connected is left alone; and one
// the user disconnected here, by the Agents page or by hand in its file,
// is never connected again, until the user connects it themselves.
func TestRemoteConnectsNewAgents(t *testing.T) {
	home := syncHome(t)
	resetRemoteCache()
	t.Cleanup(resetRemoteCache)
	fake := &remotePicksFake{picks: map[string]map[string]string{}}
	fake.set("pi", "model", "group/fast")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	if err := provider.Save(provider.Provider{ID: "office", Name: "Office", Preset: provider.RemoteMagpiePreset, Chat: srv.URL, Key: "secret",
		Models: []string{"group/smart", "group/fast"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	own := `{"defaultProvider": "anthropic", "defaultModel": "opus"}`
	writeFile(t, a.Path, own)
	ctx := context.Background()
	tick := func() { connectFromRemote([]*Agent{a}, remotePicks(ctx, 0)) }

	// off by default: nothing connected
	tick()
	if a.Wired() || readFile(a.Path) != own {
		t.Fatalf("connected with the switch off:\n%s", readFile(a.Path))
	}
	if ConnectsAgents()["office"] {
		t.Fatal("the switch is on by default")
	}

	// on: connected on the remote's pick
	SetConnectAgents("office", true)
	if !ConnectsAgents()["office"] {
		t.Fatal("the switch didn't turn on")
	}
	tick()
	if !a.Wired() || a.Values()["model"] != "magpie/office/group/fast" {
		t.Fatalf("not connected on the remote's group/fast: on %q\n%s", a.Values()["model"], readFile(a.Path))
	}

	// disconnected on the Agents page: never again
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	tick()
	tick()
	if a.Wired() {
		t.Fatal("an agent the user disconnected was connected again")
	}

	// connected by hand: the switch follows it again; then taken out by
	// hand in its file (no Disconnect mark): never again either
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	tick()
	if got := stashShared()[autoKey(a.ID)]; got != "on" {
		t.Fatalf("connected by hand, recorded %q", got)
	}
	writeFile(t, a.Path, own)
	if a.Wired() || a.Disconnected() {
		t.Fatal("the file written by hand should leave it unconnected, unmarked")
	}
	tick()
	tick()
	if a.Wired() {
		t.Fatal("an agent the user disconnected by hand in its file was connected again")
	}

	// an agent the remote hasn't connected stays as it is
	forget(autoKey(a.ID), a.ID+disconnectedKey)
	fake.mu.Lock()
	delete(fake.picks, "pi")
	fake.mu.Unlock()
	tick()
	if a.Wired() {
		t.Fatal("connected an agent the remote hasn't connected")
	}

	// disconnected on the Agents page before the switch was on (no record
	// of its own): not connected
	fake.set("pi", "model", "group/fast")
	stash(map[string]string{a.ID + disconnectedKey: "1"})
	tick()
	if a.Wired() {
		t.Fatal("an agent marked disconnected, never recorded, was connected")
	}
	forget(a.ID + disconnectedKey)

	// put back by magpie on quit (RewireOnStart connects it again): not
	// connected here, and not taken for a disconnect by hand
	fake.set("pi", "model", "group/fast")
	stash(map[string]string{autoKey(a.ID): "on", quitRestoredKey: `["pi"]`})
	tick()
	if a.Wired() || stashShared()[autoKey(a.ID)] != "on" {
		t.Fatalf("a quit-restored agent: wired %v, recorded %q", a.Wired(), stashShared()[autoKey(a.ID)])
	}
	forget(quitRestoredKey)

	// the switch off: nothing connected
	SetConnectAgents("office", false)
	tick()
	if a.Wired() {
		t.Fatal("connected with the switch turned off")
	}
}
