package observability

import (
	"net/http"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// What the usage log keeps of a call besides its tokens: the path it came
// in on, the id its vendor gave it, and, when it failed, what was said.

// ErrKeep is how much of a failure's message the log keeps.
const ErrKeep = 500

// KeepMsg is a message cut to what the log keeps of it.
func KeepMsg(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > ErrKeep {
		return string(r[:ErrKeep]) + "…"
	}
	return s
}

// RequestID is the id a vendor's reply gives the request, by the header
// Anthropic (request-id) and everyone else (x-request-id) send it in.
func RequestID(h http.Header) string {
	for _, k := range []string{"Request-Id", "X-Request-Id"} {
		if v := strings.TrimSpace(h.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

// EndpointOf is the path a call came in on, and the one it went out on to
// model when that is another protocol's, as the vendors' own docs
// write them (the vendor's base URL, which decides the rest, isn't part of
// it).
func EndpointOf(r *http.Request, from, to provider.Protocol, model string, upstreamPath func(provider.Protocol, string) string) string {
	ep := r.URL.Path
	if to != "" && to != from {
		switch to {
		case provider.Chat:
			ep += " → /v1/chat/completions"
		case provider.Responses:
			ep += " → /v1/responses"
		case provider.Anthropic:
			ep += " → /v1/messages"
		default:
			if upstreamPath != nil {
				ep += " → " + upstreamPath(to, model)
			}
		}
	}
	return ep
}

// FailedWith fills in what a call that failed said, on a usage record. A call
// its agent canceled says so in its error type too (usage.CanceledErrType),
// the record's own word for it, which no rewording of the message changes.
func FailedWith(rec *usage.Record, status int, msg, errType string) {
	if status >= 400 || msg != "" {
		if usage.CanceledBy(status, msg) {
			errType = usage.CanceledErrType
		}
		rec.Error, rec.ErrType = KeepMsg(msg), errType
	}
}

// CanceledAs marks the record an observer is given of a call or a try its
// agent canceled, which carries the status and not the message, as the
// agent's cancel, so an observer (the OTLP export) tells it from a failure.
func CanceledAs(rec *usage.Record, status int, msg string) {
	if usage.CanceledBy(status, msg) {
		rec.ErrType = usage.CanceledErrType
	}
}
