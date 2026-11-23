package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

type remotePicksFake struct {
	mu    sync.Mutex
	picks map[string]map[string]string
	asked int
}

func (f *remotePicksFake) set(agent, key, ref string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.picks[agent] == nil {
		f.picks[agent] = map[string]string{}
	}
	f.picks[agent][key] = ref
}

func (f *remotePicksFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("x-api-key") != "secret" && r.Header.Get("Authorization") != "Bearer secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Path != provider.RemoteAgentModelsPath {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(provider.AgentModels{Agents: f.picks})
}

func resetRemoteCache() {
	remoteCache.Lock()
	remoteCache.at, remoteCache.picks = time.Time{}, nil
	remoteCache.Unlock()
}

// A client of a remote magpie connects Pi on the model the remote's Pi is
// on, follows the remote's change, and keeps a model the user picks here.
func TestConnectFollowsTheRemoteMagpiesPicks(t *testing.T) {
	home := syncHome(t)
	resetRemoteCache()
	t.Cleanup(resetRemoteCache)
	fake := &remotePicksFake{picks: map[string]map[string]string{}}
	fake.set("pi", "model", "group/fast")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	if err := provider.Save(provider.Provider{ID: "aaa", Name: "AAA", Chat: "https://a.example/v1", Key: "k", Models: []string{"claude-opus-5-5"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "office", Name: "Office", Preset: provider.RemoteMagpiePreset, Chat: srv.URL, Key: "secret",
		Models: []string{"group/smart", "group/fast", "fake/claude-opus-9"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-opus-5-5"}`)

	conn, err := a.ConnectHow()
	if err != nil {
		t.Fatal(err)
	}
	if m := a.Values()["model"]; m != "magpie/office/group/fast" || conn.How != "remote" {
		t.Fatalf("connected on %q (%s), not the remote's group/fast:\n%s", m, conn.How, readFile(a.Path))
	}

	// the remote's user moves its Pi to group/smart: followed here
	fake.set("pi", "model", "group/smart")
	ctx := context.Background()
	a.followRemote(remotePicks(ctx, 0))
	if m := a.Values()["model"]; m != "magpie/office/group/smart" {
		t.Fatalf("the remote's change isn't followed: on %q", m)
	}

	// the user picks a model here: theirs, whatever the remote does after
	if err := a.Pick("model", "magpie/aaa/claude-opus-5-5"); err != nil {
		t.Fatal(err)
	}
	a.followRemote(remotePicks(ctx, 0))
	fake.set("pi", "model", "group/fast")
	a.followRemote(remotePicks(ctx, 0))
	if m := a.Values()["model"]; m != "magpie/aaa/claude-opus-5-5" {
		t.Fatalf("the user's pick was written over: on %q", m)
	}
	if rec := stashShared()[remoteKey("pi", "model")]; rec != "" {
		t.Fatalf("still followed after the user's pick: %q", rec)
	}

	// a pick the remote doesn't serve this computer is left alone
	if err := a.Pick("model", "magpie/office/group/smart"); err != nil {
		t.Fatal(err)
	}
	fake.set("pi", "model", "group/smart")
	a.followRemote(remotePicks(ctx, 0))
	fake.set("pi", "model", "group/not-listed-here")
	a.followRemote(remotePicks(ctx, 0))
	if m := a.Values()["model"]; m != "magpie/office/group/smart" {
		t.Fatalf("moved to a model this magpie doesn't list: on %q", m)
	}
	fake.set("pi", "model", "fake/claude-opus-9")
	a.followRemote(remotePicks(ctx, 0))
	if m := a.Values()["model"]; m != "magpie/office/fake/claude-opus-9" {
		t.Fatalf("followed no more after a pick this magpie didn't list: on %q", m)
	}
}

func TestConnectWithoutRemoteAsksNoOne(t *testing.T) {
	home := syncHome(t)
	resetRemoteCache()
	t.Cleanup(resetRemoteCache)
	if err := provider.Save(provider.Provider{ID: "aaa", Name: "AAA", Chat: "https://a.example/v1", Key: "k", Models: []string{"first", "claude-opus-5-5"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-opus-5-5"}`)
	conn, err := a.ConnectHow()
	if err != nil {
		t.Fatal(err)
	}
	if m := a.Values()["model"]; m != "magpie/aaa/claude-opus-5-5" || conn.How == "remote" {
		t.Fatalf("connected on %q (%s)", m, conn.How)
	}
}

func TestSharedModelsTellsTheRefs(t *testing.T) {
	home := syncHome(t)
	resetRemoteCache()
	t.Cleanup(resetRemoteCache)
	if err := provider.Save(provider.Provider{ID: "aaa", Name: "AAA", Chat: "https://a.example/v1", Key: "k", Models: []string{"m1", "claude-opus-5-5"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-opus-5-5"}`)
	if m := a.sharedModels(); len(m) != 0 {
		t.Fatalf("not connected, told %v", m)
	}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if m := a.sharedModels(); m["model"] != "aaa/claude-opus-5-5" {
		t.Fatalf("told %v", m)
	}
}
