package protocol

import (
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A backend that only streams (claude-relay-service's Responses endpoint,
// like Codex's own ChatGPT backend) turns a request that asks for one body
// away: "Stream must be set to true" (Cyrus_4433 on X). An agent that sent
// stream:false got that 400. The request is then translated on the same
// API, which always asks the upstream streamed and gives the client its
// whole reply (translate), and so from then on, as a custom tool turned
// away is (custom_tool.go).

// StreamOnlyRefused is how unfit remembers model's backend answering only
// streamed requests.
func StreamOnlyRefused(model string) string { return "stream only\x00" + model }

// RefusesWhole is whether a 400's body says the request must ask for a
// stream, while the client's body asked for one whole reply.
func RefusesWhole(proto provider.Protocol, body, reply []byte) bool {
	return (proto == provider.Chat || proto == provider.Responses) && !wirejson.StreamOf(body) && provider.StreamRequired(catalog.Words(reply))
}
