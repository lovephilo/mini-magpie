package plugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A plugin's icon is looked up for every plugin's row each poll of the
// Providers page, before the market is fetched (or with no network): the
// cached copy is read and parsed once per file modification.
func TestMarketIconParsesTheCopyOnce(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	marketMu.Lock()
	marketList = nil
	marketMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(marketCache()), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(b []byte, at time.Time) {
		t.Helper()
		if err := os.WriteFile(marketCache(), b, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(marketCache(), at, at)
	}
	old := time.Now().Add(-time.Hour)
	write([]byte(`{"version":1,"plugins":[{"package":"@magpie-community/opencode-demo-auth","name":"Demo","icon":"demo-icon","providers":["demo"],"community":true}]}`), old)
	const demo = "@magpie-community/opencode-demo-auth@0.1.0"
	if got := Icon(demo, "demo"); got != "demo-icon" {
		t.Fatalf("Icon = %q, want the copy's demo-icon", got)
	}
	if n := testing.AllocsPerRun(50, func() { Icon(demo, "demo") }); n > 20 {
		t.Fatalf("an unchanged copy: %.0f allocations a look, parsed again", n)
	}
	write([]byte(`{"version":1,"plugins":[{"package":"opencode-x-auth","name":"X","icon":"x-two","community":true}]}`), old.Add(time.Minute))
	if got := Icon("opencode-x-auth@1.0.0", "x"); got != "x-two" {
		t.Fatalf("after the copy was written again, Icon = %q", got)
	}
	os.Remove(marketCache())
	if got := Icon(demo, "demo"); got != "" {
		t.Fatalf("with no copy, Icon = %q, want empty", got)
	}
}
