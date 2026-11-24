package codex

import (
	"log"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// CompactTo is the model a Codex compaction that magpie makes (the session's
// model is one of magpie's, asked for the summary as a turn) goes on: the one
// set for Codex's compactions, "" to leave it on asked.
func CompactTo(asked string, native bool, nativeOf func(string) bool, refused func(string) string) string {
	if native {
		return ""
	}
	to := provider.CodexCompactModel()
	if to == "" || to == asked {
		return ""
	}
	if nativeOf != nil && nativeOf(to) {
		log.Printf("gateway: Codex's compaction stays on %s, not %s: %s compacts natively, and its summary only its own account reads", asked, to, to)
		return ""
	}
	if refused != nil {
		if why := refused(to); why != "" {
			log.Printf("gateway: Codex's compaction stays on %s, not %s: %s", asked, to, why)
			return ""
		}
	}
	return to
}
