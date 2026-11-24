// Package masking holds the core privacy-masking policy predicates,
// request-context keys, settings fingerprint, and narrow runtime ports
// served by plugins/redact while enabled.
package masking

import (
	"context"
	"slices"
	"sync"

	"github.com/lovephilo/mini-magpie/internal/gwmw"
	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/pii"
	"github.com/lovephilo/mini-magpie/internal/redact"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Wanted says settings st ask for anything to be masked.
func Wanted(st settings.Settings) bool {
	return st.Redact || st.RedactPersonal || len(st.RedactWords) > 0
}

// routeKey holds where a request masked on ctx may go (WithRoute).
type routeKey struct{}

// WithRoute is ctx for masking a request that may go only to route (the
// providers its model, the model's fallbacks or a routing group's members
// are served by): a text sent on it before goes as it went there
// (redact.Options.Route).
func WithRoute(ctx context.Context, route string) context.Context {
	return context.WithValue(ctx, routeKey{}, route)
}

// RouteOf returns the masking route previously attached via WithRoute.
func RouteOf(ctx context.Context) string {
	route, _ := ctx.Value(routeKey{}).(string)
	return route
}

type forcedKey struct{}

// WithForced is ctx for masking a request a gateway key holds to masking
// (access.RedactOn) whatever the settings say: where they mask nothing it
// is masked for secrets and personal data by the defaults.
func WithForced(ctx context.Context) context.Context {
	return context.WithValue(ctx, forcedKey{}, true)
}

// ForcedOf reports whether ctx forces masking via WithForced.
func ForcedOf(ctx context.Context) bool {
	forced, _ := ctx.Value(forcedKey{}).(bool)
	return forced
}

// ModelOn says Settings → Privacy's local model masks requests, as the
// user turned it on: only then is a request held back for a model that
// fails, and waited for strictWait.
func ModelOn() bool { return settings.Shared().RedactModel }

// ModelWanted says st has masking ask the local model: the user turned it
// on, or left it as it is, on by default. One who had a model downloaded,
// or picked, with it off before it was on by default had turned it off.
func ModelWanted(st settings.Settings) bool {
	switch {
	case st.RedactModel:
		return true
	case st.RedactModelOff:
		return false
	case st.RedactModelAuto:
		return true
	}
	return st.RedactModelName == "" && !onDisk()
}

var onDiskSlot hook.Slot[func() bool]

// SetOnDisk installs a test hook for checking whether a local PII model is
// installed on disk, returning a restore function.
func SetOnDisk(fn func() bool) (restore func()) { return onDiskSlot.Set(fn) }

func onDisk() bool {
	if fn, ok := onDiskSlot.Get(); ok && fn != nil {
		return fn()
	}
	for _, m := range pii.Models() {
		if m.Installed() {
			return true
		}
	}
	return false
}

type previewFunc func(string) (string, []gwmw.Hit, bool)
type modelBusyFunc func() string

var ports struct {
	mu         sync.Mutex
	previews   []*previewFunc
	modelTasks []*modelBusyFunc
}

// SetPreview registers the privacy-masking preview implementation served by
// plugins/redact until remove is called. Registrations stack; the most
// recent active one serves, and remove is idempotent and order-independent.
func SetPreview(fn func(string) (string, []gwmw.Hit, bool)) (remove func()) {
	f := previewFunc(fn)
	e := &f
	ports.mu.Lock()
	ports.previews = append(ports.previews, e)
	ports.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			ports.mu.Lock()
			ports.previews = slices.DeleteFunc(slices.Clone(ports.previews), func(x *previewFunc) bool { return x == e })
			ports.mu.Unlock()
		})
	}
}

// SetModelBusy registers the local PII model busy-status reporter served by
// plugins/redact until remove is called. Registrations stack; the most
// recent active one serves, and remove is idempotent and order-independent.
func SetModelBusy(fn func() string) (remove func()) {
	f := modelBusyFunc(fn)
	e := &f
	ports.mu.Lock()
	ports.modelTasks = append(ports.modelTasks, e)
	ports.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			ports.mu.Lock()
			ports.modelTasks = slices.DeleteFunc(slices.Clone(ports.modelTasks), func(x *modelBusyFunc) bool { return x == e })
			ports.mu.Unlock()
		})
	}
}

// ModelBusy says what the local model is doing that a request may wait on,
// for the error of one that waited too long: "" when nothing.
func ModelBusy() string {
	ports.mu.Lock()
	var fn modelBusyFunc
	if n := len(ports.modelTasks); n > 0 {
		fn = *ports.modelTasks[n-1]
	}
	ports.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return ""
}

// Preview is s as the settings would send it, and what was found in it,
// with nothing remembered. When plugins/redact is active it delegates to
// the full masking preview (including local model when enabled); otherwise
// it falls back to rule-based preview so Settings › Privacy's "Try it"
// remains usable even while the plugin is off.
func Preview(s string) (out string, hits []gwmw.Hit, off bool) {
	ports.mu.Lock()
	var fn previewFunc
	if n := len(ports.previews); n > 0 {
		fn = *ports.previews[n-1]
	}
	ports.mu.Unlock()
	if fn != nil {
		return fn(s)
	}
	st := settings.Shared()
	o := redact.Options{
		Secrets: st.Redact, Personal: st.RedactPersonal, Kinds: st.RedactKinds,
		Words: st.RedactWords, WordsAnyCase: st.RedactWordsAnyCase, WordsWhole: st.RedactWordsWhole,
		Rules: st.RedactRules, Actions: st.RedactActions, Allow: st.RedactAllow, Shape: st.RedactShape,
	}
	if !o.Secrets && !o.Personal && len(o.Words) == 0 {
		o.Secrets, o.Personal, off = true, true, true
	}
	o.Seen = func(h redact.Hit) {
		hits = append(hits, gwmw.Hit{Kind: h.Kind, By: h.By, Placeholder: h.Placeholder, Action: h.Action, Head: h.Head, Len: h.Len})
	}
	out = redact.Preview(s, o)
	return out, hits, off
}
