package provider

import (
	"context"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
	"github.com/lovephilo/mini-magpie/internal/provider/quotahist"
)

func movedTogether(a, b []BalancePoint) bool { return balance.MovedTogether(a, b) }

func sharedCardOf(q SubscriptionQuota) balance.SharedCard {
	return balance.SharedCard{
		Provider:        q.Provider,
		User:            q.User,
		From:            q.From,
		Balance:         q.Balance,
		Error:           q.Error,
		HasAsOf:         q.AsOf != nil,
		HasBalanceParts: len(q.BalanceParts) > 0,
		WideBalance:     q.wideBalance,
	}
}

func sharesAccountBalance(q SubscriptionQuota) bool {
	return balance.SharesAccountBalance(sharedCardOf(q))
}

func sharedBalanceHist(cards []SubscriptionQuota) balanceHist {
	for _, q := range cards {
		if sharesAccountBalance(q) {
			return quotahist.SharedBalance(histDir())
		}
	}
	return nil
}

func shareBalances(qs []SubscriptionQuota, h balanceHist) []SubscriptionQuota {
	cards := make([]balance.SharedCard, len(qs))
	for i, q := range qs {
		cards[i] = sharedCardOf(q)
	}
	owners := balance.ShareCards(cards, h)
	for i := range qs {
		qs[i].SharedBalance = owners[i]
	}
	return qs
}

func sharesAskedCard(ctx context.Context, kept []SubscriptionQuota, provider, user string) bool {
	r, ok := refreshing(ctx)
	if !ok || r.user == "" {
		return false
	}
	for _, q := range kept {
		if q.Provider == provider && strings.EqualFold(q.User, user) && q.SharedBalance != "" {
			return r.wants(provider, q.SharedBalance)
		}
	}
	return false
}
