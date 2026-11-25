package provider

import (
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

func walletSpendPath() string { return balance.WalletSpendPath(histDir()) }

func withWalletSpend(q SubscriptionQuota, user string, now time.Time) SubscriptionQuota {
	if q.Error != "" || q.Provider == "" || user == "" {
		return q
	}
	dir := histDir()
	var caps *WindowCaps
	for i := range q.Windows {
		w := &q.Windows[i]
		if w.Balance == nil || w.Text {
			continue
		}
		s := balance.NoteWalletSpend(dir, q.Provider+"/"+accountKey(user)+"/"+WindowCapID(w.Name), *w.Balance, w.ResetsAt, w.ResetSecs, now)
		spent, since := s.Spent, s.Since
		w.Spent, w.SpentSince = &spent, &since
		if caps == nil {
			c := AccountCapsOf(q.Provider, user)
			caps = &c
		}
		of := spent + max(*w.Balance, 0)
		if !caps.Holds() || of <= 0 {
			continue
		}
		w.Amount, w.Limit = spent, of
		w.Used = max(w.Used, spent/of*100)
	}
	return q
}
