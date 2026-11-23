package gateway

import (
	"io"
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/gateway/stream"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/stream so existing gateway
// files and tests keep concise call sites while new subpackages import
// internal/gateway/stream directly.
type TryNet = stream.TryNet
type netTrace = stream.NetTrace
type sseWriter = stream.Writer
type liveContentCounter = stream.ContentCounter

const stalledWords = stream.StalledWords

func readSSE(r io.Reader, fn func(event, data string) error) error {
	return stream.ReadSSE(r, fn)
}

func readSSEAlive(r io.Reader, fn func(event, data string) error, alive func()) error {
	return stream.ReadSSEAlive(r, fn, alive)
}

func bareErrors(r io.Reader) io.Reader                   { return stream.BareErrors(r) }
func newSSEWriter(w http.ResponseWriter) *sseWriter      { return stream.NewWriter(w) }
func newBegunSSEWriter(w http.ResponseWriter) *sseWriter { return stream.NewBegunWriter(w) }
func commentOnly(p []byte) bool                          { return stream.CommentOnly(p) }
func sentBy(p provider.Provider) string                  { return stream.SentBy(p) }
func liveContentOf(proto provider.Protocol, b []byte) int {
	return stream.ContentOf(proto, b)
}
func newStallGuard(next http.RoundTripper) stream.StallGuard {
	return stream.NewStallGuard(next)
}
