package agent

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func fakeReach(t *testing.T, answers map[string]bool) *sync.Mutex {
	t.Helper()
	var mu sync.Mutex
	was, age := reachProbe, reachAge
	reachProbe = func(base string) bool { mu.Lock(); defer mu.Unlock(); return answers[base] }
	reachAge = time.Hour
	reach.Lock()
	reach.m = nil
	reach.Unlock()
	t.Cleanup(func() {
		reachForget()
		reachProbe, reachAge = was, age
	})
	return &mu
}

func reachForget() {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		reach.Lock()
		busy := false
		for _, r := range reach.m {
			busy = busy || r.busy
		}
		if !busy {
			reach.m = nil
			reach.Unlock()
			return
		}
		reach.Unlock()
	}
	panic("a reach probe never answered")
}

func driftSettled(t *testing.T, a *Agent) *Drift {
	t.Helper()
	a.Drift()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		reach.Lock()
		busy := false
		for _, r := range reach.m {
			busy = busy || r.busy
		}
		reach.Unlock()
		if !busy {
			return a.Drift()
		}
	}
	t.Fatal("the probes never answered")
	return nil
}

// Pi on loopback is never probed: there is nothing apart from the gateway to try.
func TestLoopbackNotProbed(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	fakeReach(t, nil)
	reachProbe = func(base string) bool { mu.Lock(); asked = append(asked, base); mu.Unlock(); return false }
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	if err := a.Apply("model", "magpie/fake/m1"); err != nil {
		t.Fatal(err)
	}
	if d := driftSettled(t, a); d != nil {
		t.Fatalf("drift %+v", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 0 {
		t.Fatalf("probed %v", asked)
	}
}

func TestReachProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("asked %s", r.URL.Path)
		}
		http.Error(w, "no key", http.StatusUnauthorized)
	}))
	if !realReachProbe(srv.URL) {
		t.Fatal("a 401 taken for nothing listening")
	}
	srv.Close()
	if realReachProbe(srv.URL) {
		t.Fatal("a closed port taken for an answer")
	}
}
