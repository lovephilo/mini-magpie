package provider

import (
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
)

// ImageLane is the name of a ChatGPT account's image window (QuotaWindow.Lane).
// Drawing with gpt-image-2 counts against an allowance of its own, apart from
// Codex's 5-hour and weekly windows (#6160). /wham/usage has no image window
// (additional_rate_limits is null), but each reply of the images API tells
// it, a 200's too: x-codex-active-limit names the image limit and its
// window's headers say when it renews (#6412), which the gateway keeps
// (ImageHeard). A refusal, usage_limit_reached, rests the image model until
// the time it names, or that window's renewal (ImageRest). So the row says
// that time, or "unknown": never a share, as the share the headers tell
// stayed 0 on an account that had drawn.
const ImageLane = "images"

var (
	imageRest  hook.Slot[func(agent, user string, now time.Time) (time.Time, bool)]
	imageHeard hook.Slot[func(agent, user string, now time.Time) (CodexLimit, bool)]
)

// SetImageRest installs the gateway callback reporting when a resting
// ChatGPT account's image model comes back, returning a restore function.
func SetImageRest(fn func(agent, user string, now time.Time) (time.Time, bool)) (restore func()) {
	return imageRest.Set(fn)
}

// SetImageHeard installs the gateway callback reporting the last image window
// heard from the images API for a ChatGPT account, returning a restore function.
func SetImageHeard(fn func(agent, user string, now time.Time) (CodexLimit, bool)) (restore func()) {
	return imageHeard.Set(fn)
}

// WithImageLane is qs with a row for the image allowance added to each
// ChatGPT account's card that was read: Text and Aside, so no share is told
// and routing never reads it, with ResetsAt when a refusal or a reply's
// headers named the time it comes back and no time otherwise. A card of
// another magpie is as it came; qs and its windows, which the caches share,
// are left as they were.
func WithImageLane(qs []SubscriptionQuota, now time.Time) []SubscriptionQuota {
	out := make([]SubscriptionQuota, len(qs))
	for i, q := range qs {
		out[i] = q
		if q.Provider != "codex" || q.From != "" || q.Error != "" || q.User == "" {
			continue
		}
		ws := make([]QuotaWindow, 0, len(q.Windows)+1)
		for _, w := range q.Windows {
			if w.Lane != ImageLane {
				ws = append(ws, w)
			}
		}
		w := QuotaWindow{Name: "Image generation", Lane: ImageLane, Text: true, Aside: true, Display: "Unknown"}
		if fn, ok := imageHeard.Get(); ok {
			// the window the last drawing's reply told: its renewal, and
			// used up when it said so; "Available" while it was not
			if l, ok := fn("codex", strings.ToLower(q.User), now); ok {
				until := l.Resets
				w.Display, w.ResetsAt, w.ResetSecs = "Available", &until, int64(until.Sub(now)/time.Second)
				if l.Used >= 100 {
					w.Display = "Used up"
				}
			}
		}
		if fn, ok := imageRest.Get(); ok {
			if until, ok := fn("codex", strings.ToLower(q.User), now); ok {
				w.Display, w.ResetsAt, w.ResetSecs = "Used up", &until, int64(until.Sub(now)/time.Second)
			}
		}
		out[i].Windows = append(ws, w)
	}
	return out
}
