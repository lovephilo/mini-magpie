package warmups

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/pluginrt"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func manifest(t *testing.T) pluginrt.Manifest {
	t.Helper()
	for _, m := range pluginrt.Registered() {
		if m.ID == "warmups" {
			return m
		}
	}
	t.Fatal("warmups not registered")
	return pluginrt.Manifest{}
}

func sandbox(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
}

// Turning plugins/warmups on registers its warm-up/check-in loops; turning
// it off disposes of them; turning it back on registers them again.
func TestOnServesOffDoesNot(t *testing.T) {
	sandbox(t)
	rt := pluginrt.New([]pluginrt.Manifest{manifest(t)})
	defer rt.Stop()
	served := func(want bool) {
		t.Helper()
		if ok := provider.WarmupsServed(); ok != want {
			t.Fatalf("warmups served: %v, want %v (%+v)", ok, want, rt.Statuses())
		}
	}
	served(false)
	rt.Reconcile(map[string]bool{"warmups": true}, nil)
	served(true)
	rt.Reconcile(map[string]bool{"warmups": false}, nil)
	served(false)
	rt.Reconcile(map[string]bool{"warmups": true}, nil)
	served(true)
}

// RunWarmups dynamically starts loops when registered while serving, stops
// them when disposed, and exits cleanly when the serving context ends.
func TestRunWarmupsDynamicLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		provider.RunWarmups(ctx)
	}()

	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 2)
	var active atomic.Int32
	loop := func(lctx context.Context) {
		active.Add(1)
		started <- struct{}{}
		<-lctx.Done()
		active.Add(-1)
		stopped <- struct{}{}
	}

	remove := provider.ServeWarmups(loop)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not start after ServeWarmups")
	}
	if n := active.Load(); n != 1 {
		t.Fatalf("active loops = %d, want 1", n)
	}

	remove()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not stop after dispose")
	}
	if n := active.Load(); n != 0 {
		t.Fatalf("active loops after dispose = %d, want 0", n)
	}

	// Re-enabling starts it again, and cancelling RunWarmups stops it cleanly.
	remove2 := provider.ServeWarmups(loop)
	defer remove2()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not restart after second ServeWarmups")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunWarmups did not return on context cancel")
	}
	if n := active.Load(); n != 0 {
		t.Fatalf("active loops after context cancel = %d, want 0", n)
	}
}

func TestInUse(t *testing.T) {
	sandbox(t)
	count := func(want int) {
		t.Helper()
		if n, err := InUse(); err != nil || n != want {
			t.Fatalf("in use %d %v, want %d", n, err, want)
		}
	}
	count(0)
	if err := settings.Save(settings.Settings{
		CodexWarmup:    "week",
		CodexWarmAts:   []string{"06:00"},
		CodexWarmAtOf:  map[string]string{"alice": "07:00"},
		PluginCheckins: map[string]bool{"demo": true, "off": false},
	}); err != nil {
		t.Fatal(err)
	}
	count(4)

	if err := os.WriteFile(settings.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bak := range []string{".bak", ".lastgood"} {
		os.Remove(settings.Path() + bak)
	}
	if _, err := InUse(); err == nil {
		t.Fatal("unreadable settings counted as known")
	}
}
