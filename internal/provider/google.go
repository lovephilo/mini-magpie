package provider

import (
	"slices"
	"strings"
	"time"
)

// CodeAssist identifies the upstream Gemini Code Assist envelope used by provider plugins.
const CodeAssist Protocol = "codeassist"

func versioned(pool string) bool { return strings.ContainsAny(pool, "0123456789") }

// modelSpan is the five-hour default for an Antigravity model window
// saved without a Span.
const modelSpan = 5 * time.Hour

// PooledWindows are ws as a page of text shows them: a pool's own windows,
// named with their pool ("Gemini · 7 days"), in place of the per-model
// windows drawing on it; ws as it is when it has no pool. A model's window
// goes only for a pool window of its span: one whose pool has only its
// 7 days stays, the 5 hours it reads being the only ones to be had (#745).
func PooledWindows(ws []QuotaWindow) []QuotaWindow {
	if !slices.ContainsFunc(ws, func(w QuotaWindow) bool { return w.Pool != "" && w.Model == "" }) {
		return ws
	}
	span := func(w QuotaWindow) time.Duration {
		if w.Span == 0 && w.Model != "" {
			return modelSpan
		}
		return w.Span
	}
	pooled := func(m QuotaWindow) bool {
		return slices.ContainsFunc(ws, func(w QuotaWindow) bool {
			return w.Pool == m.Pool && w.Model == "" && w.Span == span(m)
		})
	}
	var out []QuotaWindow
	for _, w := range ws {
		switch {
		case w.Pool == "":
			out = append(out, w)
		case w.Model == "":
			w.Name = w.Pool + " · " + w.Name
			out = append(out, w)
		case !pooled(w):
			out = append(out, w)
		}
	}
	return out
}
