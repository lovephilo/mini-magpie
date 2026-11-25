package provider

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

type (
	OwnBalance      = balance.OwnBalance
	Expiring        = balance.Expiring
	Refill          = balance.Refill
	BalanceEstimate = balance.Estimate
	ExpiringLeft    = balance.ExpiringLeft
)

const (
	MaxExpiring   = balance.MaxExpiring
	MaxOwnBalance = balance.MaxOwnBalance
	RefillMonth   = balance.RefillMonth
	RefillWeek    = balance.RefillWeek
	RefillDay     = balance.RefillDay
)

// SetKeySpent installs the callback (wired by internal/usage) that sums the
// tracked USD spend on keyID since start, returning a restore function.
func SetKeySpent(fn func(keyID string, start time.Time) float64) (restore func()) {
	return balance.SetKeySpent(fn)
}

// ParseExpiring parses credit that expires ("20@2026-12-31" or "off").
func ParseExpiring(s string) (*Expiring, error) { return balance.ParseExpiring(s) }

// ParseExpiringDay parses a grant removal selector ("2026-12-31" or "20@2026-12-31").
func ParseExpiringDay(s string) (*Expiring, error) { return balance.ParseExpiringDay(s) }

// ParseOwnBalance parses a manual balance ("$20", "¥100", or "off").
func ParseOwnBalance(amount string) (*OwnBalance, error) { return balance.ParseOwnBalance(amount) }

// ParseRefill parses a refill schedule ("monthly:15", "weekly:fri", "daily", "off").
func ParseRefill(s string) (*Refill, error) { return balance.ParseRefill(s) }

func ownBalanceText(v float64, currency string) string { return balance.OwnText(v, currency) }

func normalKeyOwnBalances(m map[string]OwnBalance) map[string]OwnBalance {
	return balance.NormalOwnBalances(m)
}

// KeyOwnBalance is the balance typed for p's key keyID, and whether it has one.
func (p Provider) KeyOwnBalance(keyID string) (OwnBalance, bool) {
	b, ok := p.KeyOwnBalances[strings.ToLower(keyID)]
	return b, ok
}

// OwnBalanceEstimate is what is left of the balance typed for p's key keyID.
func (p Provider) OwnBalanceEstimate(keyID string) (BalanceEstimate, bool) {
	b, ok := p.KeyOwnBalance(keyID)
	if !ok {
		return BalanceEstimate{}, false
	}
	return balance.ComputeEstimate(b, keyID), true
}

// TakesOwnBalance reports whether p's keys may have a balance typed by hand.
func (p Provider) TakesOwnBalance() bool {
	if p.Account != nil || p.Key == "" {
		return false
	}
	return !hasBalanceSource(p)
}

func ownBalanceCard(p Provider, key, user string) (SubscriptionQuota, bool) {
	e, ok := p.OwnBalanceEstimate(keyID(key))
	if !ok {
		return SubscriptionQuota{}, false
	}
	now := time.Now()
	q := SubscriptionQuota{
		Provider: p.ID, Name: p.Name, Icon: p.Icon, User: user, Windows: []QuotaWindow{},
		Estimate: &e,
		ReadAt:   &now,
	}
	if e.Left == nil {
		q.Error = "the dollar's rate in yuan isn't known yet, so what is left of the balance in yuan can't be counted"
	} else {
		q.Balance = balance.OwnText(*e.Left, e.Currency)
		for _, x := range e.Expiring {
			if *x.Left > 0 {
				ends := x.Ends
				q.BalanceSplit = append(q.BalanceSplit, BalancePart{Text: balance.OwnText(*x.Left, e.Currency), Expires: &ends})
			}
		}
	}
	return q, true
}

// SetKeyOwnBalance sets or clears the manually typed balance for key ref of provider id.
func SetKeyOwnBalance(id, ref string, b *OwnBalance) error {
	if b != nil {
		if err := balance.CheckOwn(*b); err != nil {
			return err
		}
	}
	return editOwnBalance(id, ref, func(had OwnBalance, ok bool) (*OwnBalance, error) {
		if b == nil {
			return nil, nil
		}
		v := *b
		v.At = balance.OwnNow().UTC()
		if v.Refill == nil && ok {
			v.Refill = had.Refill
		}
		if len(v.Expiring) == 0 && ok && (v.CNY == nil) == (had.CNY == nil) {
			v.Expiring = had.Expiring
		}
		return &v, nil
	})
}

// AddKeyExpiring adds an expiring credit grant to the balance typed for key ref.
func AddKeyExpiring(id, ref string, x Expiring) error {
	if err := x.Check(); err != nil {
		return err
	}
	return editOwnBalance(id, ref, func(had OwnBalance, ok bool) (*OwnBalance, error) {
		if !ok {
			return nil, fmt.Errorf("the key has no balance typed: type the balance that stays first (0 when all of it expires)")
		}
		if len(had.Expiring) >= MaxExpiring {
			return nil, fmt.Errorf("a key has at most %d grants of credit that expires: remove one first", MaxExpiring)
		}
		x.At = balance.OwnNow().UTC()
		had.Expiring = append(slices.Clone(had.Expiring), x)
		return &had, nil
	})
}

// RemoveKeyExpiring removes matching expiring credit grants from key ref.
func RemoveKeyExpiring(id, ref string, x Expiring) error {
	return editOwnBalance(id, ref, func(had OwnBalance, ok bool) (*OwnBalance, error) {
		if !ok {
			return nil, fmt.Errorf("the key has no balance typed")
		}
		keep := slices.DeleteFunc(slices.Clone(had.Expiring), func(g Expiring) bool {
			if !x.At.IsZero() {
				return g.At.Equal(x.At)
			}
			return g.Until == x.Until && (x.Amount == 0 || g.Amount == x.Amount)
		})
		if len(keep) == len(had.Expiring) {
			return nil, fmt.Errorf("the key has no such credit that expires: %s", x.Until)
		}
		had.Expiring = keep
		return &had, nil
	})
}

// ClearKeyExpiring removes all expiring credit grants from key ref.
func ClearKeyExpiring(id, ref string) error {
	return editOwnBalance(id, ref, func(had OwnBalance, ok bool) (*OwnBalance, error) {
		if !ok {
			return nil, fmt.Errorf("the key has no balance typed")
		}
		had.Expiring = nil
		return &had, nil
	})
}

// SetKeyBalanceRefill sets or clears the refill schedule for key ref.
func SetKeyBalanceRefill(id, ref string, r *Refill) error {
	if r != nil {
		if err := r.Check(); err != nil {
			return err
		}
	}
	return editOwnBalance(id, ref, func(had OwnBalance, ok bool) (*OwnBalance, error) {
		if !ok {
			return nil, fmt.Errorf("the key has no balance typed to refill: type one first")
		}
		had.Refill = r
		return &had, nil
	})
}

func editOwnBalance(id, ref string, edit func(had OwnBalance, ok bool) (*OwnBalance, error)) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	if p.Account != nil {
		return fmt.Errorf("%s is a subscription: a balance typed by hand is for an API key", p.Name)
	}
	r, ok := p.accountRef(ref)
	if !ok {
		return fmt.Errorf("%s has no key %q", p.Name, ref)
	}
	k := strings.ToLower(r)
	m := map[string]OwnBalance{}
	for id, v := range p.KeyOwnBalances {
		m[id] = v
	}
	had, ok := m[k]
	b, err := edit(had, ok)
	if err != nil {
		return err
	}
	if b != nil {
		b.Expiring = balance.LiveGrants(*b, balance.OwnNow())
	}
	if b == nil {
		if !ok {
			return nil
		}
		delete(m, k)
	} else {
		m[k] = *b
	}
	p.KeyOwnBalances = m
	if err := Save(*p); err != nil {
		return err
	}
	keyBalanceCache.Lock()
	keyBalanceCache.data = nil
	keyBalanceCache.Unlock()
	return nil
}

type ownKey struct {
	p    Provider
	user string
}

func ownBalanceKeys(p Provider) []ownKey {
	if len(p.KeyOwnBalances) == 0 {
		return nil
	}
	others := 0
	for _, k := range p.Keys {
		if !k.Off && k.Key != "" && k.Key != p.Key {
			others++
		}
	}
	var out []ownKey
	if _, ok := p.KeyOwnBalance(keyID(p.Key)); ok {
		user := ""
		if others > 0 {
			if user = p.KeyName; user == "" {
				user = Mask(p.Key)
			}
		}
		out = append(out, ownKey{p, user})
	}
	for _, k := range p.Keys {
		if k.Off || k.Key == "" || k.Key == p.Key {
			continue
		}
		if _, ok := p.KeyOwnBalance(keyID(k.Key)); !ok {
			continue
		}
		q := p
		q.Key = k.Key
		name := k.Name
		if name == "" {
			name = Mask(k.Key)
		}
		out = append(out, ownKey{q, name})
	}
	return out
}
