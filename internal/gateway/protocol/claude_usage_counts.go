package protocol

func (u Usage) CarryUpdate(this, before Usage) Usage {
	if u.CacheWrite1h == 0 && u.CacheCreationHasCounts {
		u.CacheWrite1h = this.CacheWrite1h
	}
	return u.After(before, true)
}

// after is u, the usage of the request answering now, as told the
// client of a reply that earlier requests began (before): another try,
// the message after Claude Code's own tool call, a search round. What
// they wrote out was streamed to the client as it came, so their output
// and reasoning are added to this one's. Their prompt (input, cache
// reads and writes) is billed as the reply's Deferred and never told as
// its own: a client reads the last reply's prompt back as how full its
// conversation is, and each later request re-sent what the earlier one
// had, so a reply told the sum read twice its size and Claude Code
// compacted early (sleepy_shibe on Discord; WorkBuddy, #5115). update
// is whether u only updates what the client was told (a message_delta),
// so only the counts it has are added to.
func (u Usage) After(before Usage, update bool) Usage {
	b := before.Billed()
	u = u.Plus(Usage{Output: b.Output, Reasoning: b.Reasoning}, update)
	if b.Input+b.CacheRead+b.CacheWrite+b.CacheWrite1h == 0 {
		return u
	}
	d := Usage{Input: b.Input, CacheRead: b.CacheRead, CacheWrite: b.CacheWrite, CacheWrite1h: b.CacheWrite1h}
	if own := u.Deferred; own != nil {
		d.Input += own.Input
		d.Output += own.Output
		d.CacheRead += own.CacheRead
		d.CacheWrite += own.CacheWrite
		d.CacheWrite1h += own.CacheWrite1h
		d.Reasoning += own.Reasoning
	}
	u.Deferred = &d
	return u
}

// plus adds v's counts to u's; only to those u has, when it only updates
// what the client was told.
func (u Usage) Plus(v Usage, only bool) Usage {
	if only && u.CacheWrite > 0 && !u.CacheCreationHasCounts && u.CacheWrite1h == 0 {
		u.CacheCreationReported = false
	}
	for _, f := range []struct{ a, b *int }{{&u.Input, &v.Input}, {&u.Output, &v.Output}, {&u.CacheRead, &v.CacheRead}, {&u.Reasoning, &v.Reasoning}} {
		if *f.a > 0 || !only {
			*f.a += *f.b
		}
	}
	writes := u.CacheWrite > 0
	if writes || !only {
		u.CacheWrite += v.CacheWrite
	}
	if u.CacheWrite1h > 0 || u.CacheCreationHasCounts || !only {
		u.CacheWrite1h += v.CacheWrite1h
	}
	if !only {
		u.CacheCreationReported = u.CacheCreationReported || v.CacheCreationReported
	}
	return u
}
