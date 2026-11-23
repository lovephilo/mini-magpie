package provider

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/quotahist"
)

// Package bridge to internal/provider/quotahist preserving the public provider
// quota/balance/daily-credits history and BalanceNumber APIs.
type (
	QuotaPoint   = quotahist.Point
	QuotaLine    = quotahist.Line
	QuotaHistory = quotahist.History
	BalancePoint = quotahist.BalancePoint
	BalanceTrend = quotahist.BalanceTrend
	DailyCredits = quotahist.DailyCredits
	DayCredits   = quotahist.DayCredits
)

type (
	quotaHist      = quotahist.Table
	balanceHist    = quotahist.BalanceTable
	currencyAmount = quotahist.CurrencyAmount
)

const balanceHistGap = quotahist.BalanceHistGap

func histDir() string                                      { return filepath.Dir(Path()) }
func quotaHistPath() string                                { return quotahist.QuotaPath(histDir()) }
func balanceHistPath() string                              { return quotahist.BalancePath(histDir()) }
func creditsPath() string                                  { return quotahist.CreditsPath(histDir()) }
func quotaHistKey(provider, user string) string            { return quotahist.Key(provider, user) }
func newCycle(a, b QuotaPoint) bool                        { return quotahist.NewCycle(a, b) }
func addPoint(pts []QuotaPoint, n QuotaPoint) []QuotaPoint { return quotahist.AddPoint(pts, n) }

// QuotaHistoryData is this computer's history as kept, for the usage sync to share.
func QuotaHistoryData() []byte { return quotahist.QuotaData(histDir()) }

// MergeQuotaHistory merges another computer's history into this one's.
func MergeQuotaHistory(data []byte, now time.Time) error {
	return quotahist.MergeQuota(histDir(), data, now)
}

// QuotaHistories returns every account's windows' points since since.
func QuotaHistories(since time.Time, provider, user string) []QuotaHistory {
	return quotahist.Histories(histDir(), since, provider, user)
}

// QuotaHistorySince is the start of a range days long to now.
func QuotaHistorySince(days string, now time.Time) time.Time {
	return quotahist.Since(days, now)
}

// BalanceNumber parses the numeric amount from a vendor-formatted balance string.
func BalanceNumber(s string) (float64, bool) { return quotahist.BalanceNumber(s) }

func balanceCurrencies(s string) []currencyAmount { return quotahist.BalanceCurrencies(s) }
func currencyHistKey(key, sign string) string     { return quotahist.CurrencyKey(key, sign) }
func readBalanceHist() balanceHist                { return quotahist.ReadBalance(histDir()) }
func writeBalanceHist(h balanceHist)              { quotahist.WriteBalance(histDir(), h) }
func writeQuotaHist(h quotaHist)                  { quotahist.WriteQuota(histDir(), h) }
func balanceTrend(pts []BalancePoint, now time.Time) *BalanceTrend {
	return quotahist.ComputeBalanceTrend(pts, now)
}

func windowSpan(w QuotaWindow) time.Duration { return quotahist.WindowSpan(w.Name, w.Span) }

func windowSample(w QuotaWindow) quotahist.WindowSample {
	return quotahist.WindowSample{
		Name:      w.Name,
		LineName:  w.LineName(),
		Used:      w.Used,
		Amount:    w.Amount,
		Limit:     w.Limit,
		Unit:      w.Unit,
		Display:   w.Display,
		Aside:     w.Aside,
		Unlimited: w.Unlimited,
		Text:      w.Text,
		NoShare:   w.noShare,
		Family:    w.Family,
		ResetsAt:  w.ResetsAt,
		ResetSecs: w.ResetSecs,
		Span:      w.Span,
	}
}

func cardSamples(qs []SubscriptionQuota) []quotahist.CardSample {
	samples := make([]quotahist.CardSample, len(qs))
	for i, q := range qs {
		ws := make([]quotahist.WindowSample, len(q.Windows))
		for j, w := range q.Windows {
			ws[j] = windowSample(w)
		}
		samples[i] = quotahist.CardSample{
			Provider: q.Provider,
			User:     q.User,
			Error:    q.Error,
			AsOf:     q.AsOf,
			ReadAt:   q.ReadAt,
			Windows:  ws,
		}
	}
	return samples
}

func pointOf(w QuotaWindow, at, now time.Time) (QuotaPoint, bool) {
	return quotahist.PointOf(windowSample(w), at, now)
}

func noteQuotaHistory(qs []SubscriptionQuota, now time.Time) {
	quotahist.NoteQuota(histDir(), cardSamples(qs), now)
}

func noteDailyCredits(qs []SubscriptionQuota, now time.Time) {
	quotahist.NoteDailyCredits(histDir(), cardSamples(qs), now)
}

func withDailyCredits(qs []SubscriptionQuota, now time.Time) []SubscriptionQuota {
	all := quotahist.DailyCreditsFor(histDir(), cardSamples(qs), now)
	if all == nil {
		return qs
	}
	out := slices.Clone(qs)
	for i, ds := range all {
		if len(ds) > 0 {
			out[i].Daily = ds[0]
		}
		if len(ds) > 1 {
			out[i].MoreDaily = ds[1:]
		}
	}
	return out
}

func noteBalanceHistory(qs []SubscriptionQuota, now time.Time) {
	samples := make([]quotahist.BalanceSample, len(qs))
	for i, q := range qs {
		samples[i] = quotahist.BalanceSample{
			Provider:        q.Provider,
			User:            q.User,
			Error:           q.Error,
			AsOf:            q.AsOf,
			ReadAt:          q.ReadAt,
			Balance:         q.Balance,
			HasBalanceParts: len(q.BalanceParts) > 0,
			HasEstimate:     q.Estimate != nil,
		}
	}
	trends := quotahist.NoteBalance(histDir(), samples, now)
	for i, tr := range trends {
		if tr != nil {
			qs[i].BalanceTrend = tr
		}
	}
}

// noteCardHistory keeps what an account's cards among qs tell over time:
// each window's share (noteQuotaHistory) and, for a card that tells a
// balance and no window, its balance, with the trend set on that card as
// KeyBalances sets it on a key's.
func noteCardHistory(qs []SubscriptionQuota, now time.Time) {
	noteQuotaHistory(qs, now)
	var idx []int
	for i, q := range qs {
		if q.Balance != "" && len(q.Windows) == 0 && len(q.BalanceParts) == 0 {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	sub := make([]SubscriptionQuota, len(idx))
	for j, i := range idx {
		sub[j] = qs[i]
	}
	noteBalanceHistory(sub, now)
	for j, i := range idx {
		qs[i].BalanceTrend = sub[j].BalanceTrend
	}
}
