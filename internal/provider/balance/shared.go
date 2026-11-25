package balance

import (
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/quotahist"
)

// Move describes a balance's latest change from one amount to another, first
// observed at At.
type Move struct {
	From, To float64
	At       time.Time
}

// LastMove returns the latest amount change in pts, or false if none exists.
func LastMove(pts []quotahist.BalancePoint) (Move, bool) {
	k := len(pts)
	if k < 2 {
		return Move{}, false
	}
	to := pts[k-1].Amount
	i := k - 1
	for i > 0 && pts[i-1].Amount == to {
		i--
	}
	if i == 0 {
		return Move{}, false
	}
	return Move{From: pts[i-1].Amount, To: to, At: pts[i].At}, true
}

// MovedTogether reports whether two balance series made the same latest change
// within BalanceHistGap of each other.
func MovedTogether(a, b []quotahist.BalancePoint) bool {
	ma, ok := LastMove(a)
	mb, ok2 := LastMove(b)
	if !ok || !ok2 || ma.From != mb.From || ma.To != mb.To {
		return false
	}
	d := ma.At.Sub(mb.At)
	return d <= quotahist.BalanceHistGap && -d <= quotahist.BalanceHistGap
}

// SharedCard holds the card fields needed to detect keys reading one account's
// shared balance.
type SharedCard struct {
	Provider        string
	User            string
	From            string
	Balance         string
	Error           string
	HasAsOf         bool
	HasBalanceParts bool
	WideBalance     bool
}

// SharesAccountBalance reports whether c is a fresh single-amount account-wide
// key balance card eligible for shared-balance deduplication.
func SharesAccountBalance(c SharedCard) bool {
	return c.WideBalance && c.User != "" && c.Balance != "" && c.Error == "" && !c.HasAsOf &&
		!c.HasBalanceParts && quotahist.BalanceCurrencies(c.Balance) == nil
}

// ShareCards computes the SharedBalance owner name for each card in cards
// using balance history h. Returns a parallel slice of owner usernames (empty
// where unshared).
func ShareCards(cards []SharedCard, h quotahist.BalanceTable) []string {
	out := make([]string, len(cards))
	if h == nil {
		return out
	}
	for i := range cards {
		a := cards[i]
		if out[i] != "" || !SharesAccountBalance(a) {
			continue
		}
		for j := i + 1; j < len(cards); j++ {
			b := cards[j]
			if out[j] != "" || b.Provider != a.Provider || b.From != a.From || b.Balance != a.Balance || !SharesAccountBalance(b) {
				continue
			}
			if MovedTogether(h[quotahist.Key(a.Provider, a.User)], h[quotahist.Key(b.Provider, b.User)]) {
				out[i], out[j] = a.User, a.User
			}
		}
	}
	return out
}
