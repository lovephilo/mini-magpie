package agent

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/edit"
)

// legacyID is what agents knew the gateway by before magpie was called magpie.
const legacyID = "dial"

// RenameLegacy migrates model references from dial/, magpie's old name.
// Pi's old provider entry is removed after its model references move.
func RenameLegacy() {
	for _, a := range All() {
		// Bundled plugins have never written dial/ references. A shared
		// file may still belong to an older client (e.g. OpenCode 1).
		if strings.HasPrefix(a.Plugin, "builtin:") {
			continue
		}
		if _, err := os.Stat(a.Path); err != nil {
			continue
		}
		for i := range a.Fields {
			f := &a.Fields[i]
			if strings.HasSuffix(f.Key, "effort") {
				// a thinking level, never a model: Pi's is read against
				// the models it offers, the whole catalog built at start
				// up for it (~52 MB with a real account's providers)
				continue
			}
			if rest, ok := strings.CutPrefix(f.Get(), legacyID+"/"); ok {
				// dial/… is what magpie wrote under its old name: magpie set
				// the agent up (setUp)
				if f.Set(magpieID+"/"+rest) == nil {
					record(a.ID, f.Key, f.Get())
				}
			}
		}
		if a.ID == "pi" {
			_ = edit.DelJSON(filepath.Join(a.Dir, "models.json"), "providers."+legacyID)
		}
	}
}
