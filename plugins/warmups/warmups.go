// Package warmups is warm-up and check-in: start a subscription's usage
// window at a time the user picks, and claim vendors' daily check-in
// credits. While one is set, it stays on.
package warmups

import (
	"github.com/lovephilo/mini-magpie/internal/pluginrt"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func init() {
	pluginrt.Register(pluginrt.Manifest{
		ID: "warmups", API: "^1", Requires: []string{"window", "settings", "gateway"},
		Name: "Warm-up and check-in", Sub: "Start a subscription's usage window at a time you pick, and claim vendors' daily check-in credits",
		Opens: "providers",
		One:   "1 warm-up or check-in on", Many: "{n} warm-ups and check-ins on",
		InUse: InUse,
		Parts: []pluginrt.Part{{Slot: "part", Key: "warmups"}},
		Apply: func(c *pluginrt.Ctx) error {
			c.OnDispose(provider.ServeWarmups(
				provider.KeepCodexWindowsWarm,
				provider.KeepPluginsCheckedIn,
			))
			return nil
		},
	})
}

// InUse counts configured Codex warm-ups and enabled plugin check-ins; an
// unreadable settings.json returns an error so the plugin stays on.
func InUse() (int, error) {
	s, err := settings.LoadChecked()
	if err != nil {
		return 0, err
	}
	n := count(s.CodexWarmup != "", len(s.CodexWarmAts) > 0)
	n += len(s.CodexWarmAtOf)
	for _, on := range s.PluginCheckins {
		n += count(on)
	}
	return n, nil
}

func count(on ...bool) int {
	n := 0
	for _, b := range on {
		if b {
			n++
		}
	}
	return n
}
