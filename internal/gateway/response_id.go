package gateway

import "github.com/lovephilo/mini-magpie/internal/provider"

// usageEncoder reads the encoder's chosen ID after it starts writing. Upstream
// IDs can be absent or acquire a protocol prefix, so KStart.MsgID is not enough.
// In multi-round replies the encoder keeps the single client response ID.
type usageEncoder struct {
	streamEncoder
	usage *Usage
}

func (e *usageEncoder) capture() {
	var id string
	switch enc := e.streamEncoder.(type) {
	case *responsesEncoder:
		id = enc.ResponseID()
	case *anthropicEncoder:
		id = enc.ResponseID()
	case *chatEncoder:
		id = enc.ResponseID()
	case *geminiEncoder:
		id = enc.ResponseID()
	}
	if id != "" {
		e.usage.ResponseID = id
	}
}

func (e *usageEncoder) Event(ev Event) {
	e.streamEncoder.Event(ev)
	e.capture()
}

func (e *usageEncoder) Finish() {
	e.streamEncoder.Finish()
	e.capture()
}

// Parse the already-rendered object: rendering again would generate a different
// ID for upstreams that don't supply one.
func renderUsage(proto provider.Protocol, res Result, req *Request, usage *Usage) []byte {
	out := render(proto, res, req)
	sniff := newSniffer(proto, "application/json")
	sniff.write(out)
	usage.ResponseID = sniff.usage().ResponseID
	return out
}
