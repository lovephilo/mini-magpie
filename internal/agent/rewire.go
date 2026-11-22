package agent

import (
	"fmt"
	"strings"
)

// The gateway's port is set in Settings (Magic_zero on Discord): every
// agent magpie connected has the gateway's URL written into its config, so
// moving the gateway moves them too. Before the port changes, OnGateway
// notes which agents reach the gateway where it is; once it has moved,
// Rewire sets each of them again, which writes the URL it has now.

// OnGateway are the agents connected to magpie whose configs reach the
// gateway at its address now: none of their wiring is off.
func OnGateway() []*Agent {
	var out []*Agent
	for _, a := range All() {
		if len(a.Fields) == 0 || !a.Wired() {
			continue
		}
		if d := a.Drift(); d != nil && d.Kind == "unwired" {
			continue // taken off magpie before: the user's to set again
		}
		out = append(out, a)
	}
	return out
}

// Rewire updates the gateway address for the agents captured by OnGateway
// before it moved. It returns the names of the agents it rewired and any
// errors.
func Rewire(as []*Agent) (moved []string, err error) {
	var off []*Agent
	for _, a := range as {
		if d := a.Drift(); d != nil && d.Kind == "unwired" {
			off = append(off, a)
		}
	}
	moved, errs := setAgain(off)
	return moved, joinErrs(errs)
}

// Rekey sets again those of as, taken by OnGateway before LAN sharing was
// turned on or off or its key made anew, that reach the gateway from beyond
// loopback (an agent in a WSL distro under NAT): the key they send there is
// the sharing key while sharing is on (keyAt), so it changed with it. One
// connected while nothing was shared kept gateway.Token, which the gateway
// turns away from beyond loopback, after sharing was turned on for it.
func Rekey(as []*Agent) (moved []string, err error) {
	var away []*Agent
	for _, a := range as {
		if a.Gateway != nil && onAnotherMachine(a.Gateway()) {
			away = append(away, a)
		}
	}
	moved, errs := setAgain(away)
	return moved, joinErrs(errs)
}

// setAgain sets each agent's wiring again, keeping what it had before
// magpie, and says the names of those it set and what one failed with.
func setAgain(as []*Agent) (moved []string, errs []error) {
	for _, a := range as {
		// set again on the old URL, an agent reads as not routed through
		// magpie yet, and its set notes the old URL, magpie's token and
		// model as what it had before magpie: what it really had is kept,
		// for switching it off to put back
		was := map[string]string{}
		for k, v := range stashShared() {
			if strings.HasPrefix(k, a.ID+".") && !strings.HasSuffix(k, wiredAt) {
				was[k] = v
			}
		}
		e := reset(a)
		// A plugin keeps the originals in its own wiring record. Leave its
		// newly written address and any concurrent changes to other agents.
		if len(was) > 0 {
			e = joinErrs([]error{e, stash(was)})
		}
		if e != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.Name, e))
			continue
		}
		if a.Sync != nil {
			_ = a.Sync()
		}
		moved = append(moved, a.Name)
	}
	return moved, errs
}

// joinErrs is errs as one error, "; " between them; nil for none.
func joinErrs(errs []error) (err error) {
	for _, e := range errs {
		if e == nil {
			continue
		}
		if err == nil {
			err = e
		} else {
			err = fmt.Errorf("%w; %w", err, e)
		}
	}
	return err
}

// reset sets an agent's wiring again: one joined beside its own models
// joined again, any other's fields set again.
func reset(a *Agent) error {
	if a.Native != nil {
		return a.Native.Connect()
	}
	if a.Join != nil && a.Joined != nil && a.Joined() {
		ok, err := a.Join()
		if err != nil || ok {
			return err
		}
	}
	return a.Reapply()
}

// wiredAt ends a stash key holding the gateway address magpie last wrote
// into an agent's config, which a move of the gateway updates.
const wiredAt = ".wired_at"
