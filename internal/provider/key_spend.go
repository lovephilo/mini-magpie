package provider

import (
	"fmt"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

type SpendCap = balance.SpendCap

const (
	SpendDay    = balance.SpendDay
	SpendMonth  = balance.SpendMonth
	SpendTotal  = balance.SpendTotal
	MaxSpendCap = balance.MaxSpendCap
)

// ParseSpendCap parses a spend cap from CLI input.
func ParseSpendCap(amount, period string) (*SpendCap, error) {
	return balance.ParseSpendCap(amount, period)
}

func checkSpendCap(c SpendCap) error { return balance.CheckSpendCap(c) }

func normalKeySpendCaps(m map[string]SpendCap) map[string]SpendCap {
	return balance.NormalSpendCaps(m)
}

// KeySpendCap is the spend cap of p's key keyID, and whether it has one.
func (p Provider) KeySpendCap(keyID string) (SpendCap, bool) {
	c, ok := p.KeySpendCaps[strings.ToLower(keyID)]
	return c, ok && c.USD > 0
}

// SetKeySpendCap sets or clears the spend cap for key ref of provider id.
func SetKeySpendCap(id, ref string, c *SpendCap) error {
	if c != nil {
		if err := balance.CheckSpendCap(*c); err != nil {
			return err
		}
	}
	p, err := Find(id)
	if err != nil {
		return err
	}
	if p.Account != nil {
		return fmt.Errorf("%s is a subscription: a spend cap is for an API key (an account's cap is a share of its usage windows, magpie provider account-cap)", p.Name)
	}
	r, ok := p.accountRef(ref)
	if !ok {
		return fmt.Errorf("%s has no key %q", p.Name, ref)
	}
	k := strings.ToLower(r)
	m := map[string]SpendCap{}
	for id, v := range p.KeySpendCaps {
		m[id] = v
	}
	if c == nil {
		if _, had := m[k]; !had {
			return nil
		}
		delete(m, k)
	} else {
		v := *c
		v.Since = time.Time{}
		if v.Period == SpendTotal {
			v.Since = time.Now().UTC().Truncate(time.Second)
			if was, had := m[k]; had && was.Period == SpendTotal && !was.Since.IsZero() {
				v.Since = was.Since
			}
		}
		m[k] = v
	}
	p.KeySpendCaps = m
	return Save(*p)
}
