package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An unchanged catalog refresh leaves Pi and the installed plugin's files
// untouched so their config watchers stay idle.
func TestSecondSyncWritesNothing(t *testing.T) {
	pluggedHome(t, aiderSrc)
	pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
	mustApply(t, pi, "model", "magpie/deepseek/pro")
	mustApply(t, aider, "model", "magpie/deepseek/flash")
	SyncCatalog()
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	paths := []string{pi.Path, filepath.Join(pi.Dir, "models.json"), aider.Path}
	for _, path := range paths {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	SyncCatalog()
	for _, path := range paths {
		if got := modTime(t, path); !got.Equal(old) {
			t.Errorf("second sync wrote %s", path)
		}
	}
}
