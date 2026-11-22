package provider

// SignInMoves describes the account switching policy shown beside the
// ChatGPT accounts on the Providers page.
type SignInMoves struct {
	// Mode is "kept" for a pinned account, "off" for a disabled or hidden
	// subscription, or "moves" for automatic switching.
	Mode string `json:"mode"`
	// Share: the share of a window at which the account it is on counts
	// spent and is moved off (SpentShareOf); 100 is used up. Only "moves".
	Share float64 `json:"share,omitempty"`
	// Back: once the account moved off has room again, the agent is
	// signed back in to it (returnsToFirst). Only "moves".
	Back bool `json:"back,omitempty"`
}

// SignInMovesOf is SignInMoves for agent; nil for one whose sign-in magpie
// never moves.
func SignInMovesOf(agent string) *SignInMoves {
	if !BuiltinSubscription(agent) {
		return nil
	}
	if leftAlone(agent) {
		return &SignInMoves{Mode: "off"}
	}
	share, keep := loginSwitching(agent)
	if keep {
		return &SignInMoves{Mode: "kept"}
	}
	return &SignInMoves{Mode: "moves", Share: share, Back: returnsToFirst(agent)}
}
