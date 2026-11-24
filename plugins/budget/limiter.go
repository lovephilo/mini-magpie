package budget

import (
	"time"

	"github.com/lovephilo/mini-magpie/internal/access"
	coreBudget "github.com/lovephilo/mini-magpie/internal/budget"
	"github.com/lovephilo/mini-magpie/internal/gwbudget"
)

// Limiter enforces gateway key limits at the gateway's budget extension
// point (gwbudget.Limiter + gwbudget.Spender), backed by the core usage
// ledger and in-flight reservation store.
type Limiter struct{}

func (Limiter) Reserve(who access.Identity, body int64, model string, now time.Time) (func(), gwbudget.Refusal) {
	release, refused := coreBudget.Reserve(who, body, model, now)
	if refused != nil {
		return nil, refused
	}
	return release, nil
}

func (Limiter) Spent(who access.Identity, now time.Time) []access.SpentScope {
	return coreBudget.Spent(who, now)
}

var (
	_ gwbudget.Limiter = Limiter{}
	_ gwbudget.Spender = Limiter{}
)
