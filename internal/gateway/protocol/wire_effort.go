package protocol

import (
	"cmp"
	"context"
	"net/http"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// ThinkingBackOn is req with the thinking off it asked for taken back, for
// a model that refused it: at the least the model has, as a request asking
// none was sent before thinking could be turned off (#1636).
func ThinkingBackOn(p provider.Provider, model string, req *Request) *Request {
	r := *req
	r.ThinkOff = false
	if r.Effort == "" || OffEffort(r.Effort) {
		r.Effort = OnEffort(p, model)
	}
	return &r
}

// WireAt is where a translated request leaves the reasoning it was built
// at, for the log (wireEffortOf); Set says it was.
type WireAt struct {
	Effort string
	Set    bool
	// Tier: the service tier the try's request went out at, whichever
	// path sent it (noteWireTier)
	Tier string
	// Model: the model id the plugin the try went to said it sent its
	// vendor (NoteWireModel)
	Model string
}

type wireAtKey struct{}

// WithWireAt is ctx carrying w, which forwardTranslated fills.
func WithWireAt(ctx context.Context, w *WireAt) context.Context {
	return context.WithValue(ctx, wireAtKey{}, w)
}

// WireAtFrom returns the WireAt stored in ctx, or nil.
func WireAtFrom(ctx context.Context) *WireAt {
	w, _ := ctx.Value(wireAtKey{}).(*WireAt)
	return w
}

// NoteWireEffort leaves, where the request's context has a place for it,
// the reasoning req goes to to at.
func NoteWireEffort(ctx context.Context, to provider.Protocol, req *Request) {
	w := WireAtFrom(ctx)
	if w == nil {
		return
	}
	if e, ok := WireEffort(to, req); ok {
		w.Effort, w.Set = e, true
	}
}

// WireEffort is the reasoning a request built from req asks the model for,
// in the words the log uses: what the client asked can go as another
// level once translated — effort none and minimal read as low where the
// model's levels don't say it can stop (EffortOf), thinking turned off
// goes as off to Anthropic's API — and the log said the one asked while
// another was sent (#1636). false for an API whose builder says it its own
// way (Gemini's levels and budgets), which the log leaves as asked.
func WireEffort(to provider.Protocol, req *Request) (string, bool) {
	switch {
	case req.GeminiCompat:
		return "", false
	case to == provider.Anthropic:
		if req.ThinkOff {
			return "none", true
		}
		return req.Effort, true
	case to == provider.Chat || to == provider.Responses:
		return req.Effort, true
	}
	return "", false
}

// NoteWireModel leaves, where the request's context has a place for it, the
// model id a plugin's answer res says it sent its vendor
// (provider.SentModelHeader). Only a plugin is taken at its word: a vendor
// or a relay naming one is not what magpie sent.
func NoteWireModel(ctx context.Context, p provider.Provider, res *http.Response) {
	if res == nil || !p.IsPlugin() {
		return
	}
	m := strings.TrimSpace(res.Header.Get(provider.SentModelHeader))
	res.Header.Del(provider.SentModelHeader)
	w := WireAtFrom(ctx)
	if w == nil || m == "" || len(m) > 200 {
		return
	}
	w.Model = m
}

// WireName is the model id a try went out under, when it is another than
// model, the id magpie asked it for: what the plugin said it sent, else the
// name the user gave the model upstream (sentAs, provider.SentNameOnIn).
func WireName(model, plugin, sentAs string) string {
	if w := cmp.Or(plugin, sentAs); w != model {
		return w
	}
	return ""
}
