package routing

import (
	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/routes"
)

// keyRouted is g as a request with who's gateway key routes it: by the
// key's own routing (access.Key.Routing, justforlxz on X) when it sets
// one, else by the group's. A manual group sends to the member picked on
// its card whatever the key says, and a group in g, or a provider in it
// routed its own way, keeps its own routing as it always does (planLevel):
// the key's routing, as the group's, picks between them.
func KeyRouted(who access.Identity, g provider.Group) provider.Group {
	switch {
	case who.Routing == "" || g.Routing == provider.Manual:
	case who.Routing == access.RoutingSmart:
		g.Routing = ""
	default:
		g.Routing = who.Routing
	}
	return g
}

// RoutingOf is how a pool routed so is routed now. A routing no strategy
// serves (routes.Served: plugins/rotation off) is its listed order, In
// order's, and so is what the core does for one besides ordering it: a
// turn's mark, spreading a group's sessions, sending the rate limited back
// and a group's heads.
func RoutingOf(routing string) string {
	if routing == "" || routing == provider.Manual || routes.Served(routing) {
		return routing
	}
	return provider.Ordered
}

// KeepsWeek: routed so, a pool keeps an account running low on its week
// alone with those that have room (routes.Seat.WeekLow): Smart and Use
// before expiry, which spend what a reset would lose.
func KeepsWeek(routing string) bool {
	r := RoutingOf(routing)
	return r == "" || r == provider.Pace
}

// GoesRound: routed so, a pool goes round by itself (in turn, by weight),
// so its first is marked as the turn's and the rate limited aren't sent
// back.
func GoesRound(routing string) bool {
	r := RoutingOf(routing)
	return r == provider.Rotate || r == provider.Weighted
}
