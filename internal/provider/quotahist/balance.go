package quotahist

// A key's balance over time (TJHHHH on Discord): each balance magpie reads
// anyway (KeyBalances, a minute apart at most while something asks) is kept
// as a point — when it was read and the amount — so the balance's card can
// draw it, as the subscriptions' windows are (quota_history.go), and say
// when it runs out at the pace it has been spent: a least-squares line
// through the points since the last top-up, over the last balanceFitSpan.
//
// Kept in balance-history.json, by provider and key name: the amount only,
// no key and nothing else of the vendor's. A balance kept from before
// (AsOf), failed, or told as several amounts or a percent (BalanceParts)
// isn't one to keep. A balance in several currencies at once (DeepSeek's
// "$11.12 · ¥-0.05") keeps a line for each currency under a key of its
// own (balanceCurrencies), and its card draws the first one's. Points come at least balanceHistGap apart (a nearer one
// moves the last instead), and a run of the same amount is its first and
// last point only. Points older than balanceHistKept go, and a key keeps
// balanceHistMax.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/lastgood"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

const (
	balanceHistKept = 45 * 24 * time.Hour
	balanceHistMax  = 4000
	// BalanceHistGap is the minimum spacing between consecutive balance points.
	BalanceHistGap = 5 * time.Minute
	balanceHistGap = BalanceHistGap
	// the points a trend is drawn from, and fitted over
	balanceShowSpan = 14 * 24 * time.Hour
	balanceFitSpan  = 7 * 24 * time.Hour
	// a fit needs this many points, this far apart first to last
	balanceFitPoints = 3
	balanceFitMin    = time.Hour
	// a runs-out further than this isn't said
	balanceRunsOutMax = 365 * 24 * time.Hour
)

// BalancePoint is one reading of a balance: Amount was left at At.
type BalancePoint struct {
	At     time.Time `json:"at"`
	Amount float64   `json:"amount"`
}

// BalanceTrend is a balance's points over balanceShowSpan, oldest first,
// and the line fitted through the latest of them: spent PerDay a day,
// from FitFrom (the amount FitStart then) to now (FitNow), running out at
// RunsOut. With no fit (too few points, or a top-up just now) only Points.
type BalanceTrend struct {
	Points   []BalancePoint `json:"points"`
	FitFrom  *time.Time     `json:"fitFrom,omitempty"`
	FitStart float64        `json:"fitStart,omitempty"`
	FitNow   float64        `json:"fitNow,omitempty"`
	PerDay   float64        `json:"perDay,omitempty"`
	RunsOut  *time.Time     `json:"runsOut,omitempty"`
	// Currency is the sign the points are in ("$"), set when the balance
	// is told in several currencies and the points are only the first's
	Currency string `json:"currency,omitempty"`
}

// BalanceTable is the persisted balance-history map: key ("provider|user") → points.
type BalanceTable map[string][]BalancePoint

// BalanceSample carries the subset of a card needed to record and project its balance trend.
type BalanceSample struct {
	Provider        string
	User            string
	Error           string
	AsOf            *time.Time
	ReadAt          *time.Time
	Balance         string
	HasBalanceParts bool
	HasEstimate     bool
}

var balanceHistMu sync.Mutex

// BalancePath returns the balance-history.json path under dir.
func BalancePath(dir string) string { return filepath.Join(dir, "balance-history.json") }

// balanceHistShared is the file as last parsed, while it is unchanged
// (filememo): every usage read gives each balance its trend from it, and
// the file runs to hundreds of KB. It is shared: never changed.
func balanceHistShared(path string) BalanceTable {
	h, err := filememo.Read("balance-history", path, func(b []byte) (BalanceTable, error) {
		h := BalanceTable{}
		if json.Unmarshal(b, &h) != nil || h == nil {
			return BalanceTable{}, nil
		}
		return h, nil
	})
	if err != nil || h == nil {
		return BalanceTable{}
	}
	return h
}

// SharedBalance returns a read-only view of the memoized balance history under
// dir, synchronized under balanceHistMu. Callers must not mutate the returned map.
func SharedBalance(dir string) BalanceTable {
	balanceHistMu.Lock()
	defer balanceHistMu.Unlock()
	return balanceHistShared(BalancePath(dir))
}

// RenameBalanceKeys remaps keys in balance-history.json under dir atomically
// under balanceHistMu (used when folding single-key providers).
func RenameBalanceKeys(dir string, remap func(key string) (string, bool)) {
	balanceHistMu.Lock()
	defer balanceHistMu.Unlock()
	if _, err := os.Stat(BalancePath(dir)); err != nil {
		return
	}
	h := readBalanceLocked(dir)
	changed := false
	for k, pts := range h {
		if to, ok := remap(k); ok {
			delete(h, k)
			h[to] = append(h[to], pts...)
			changed = true
		}
	}
	if changed {
		writeBalanceLocked(dir, h)
	}
}

// ReadBalance returns a mutable copy of the balance history file under dir.
func ReadBalance(dir string) BalanceTable {
	balanceHistMu.Lock()
	defer balanceHistMu.Unlock()
	return readBalanceLocked(dir)
}

func readBalanceLocked(dir string) BalanceTable {
	h := balanceHistShared(BalancePath(dir))
	out := make(BalanceTable, len(h))
	for k, pts := range h {
		out[k] = slices.Clone(pts)
	}
	return out
}

// WriteBalance persists h to balance-history.json under dir.
func WriteBalance(dir string, h BalanceTable) {
	balanceHistMu.Lock()
	defer balanceHistMu.Unlock()
	writeBalanceLocked(dir, h)
}

func writeBalanceLocked(dir string, h BalanceTable) {
	b, err := json.Marshal(h)
	if err != nil {
		return
	}
	path := BalancePath(dir)
	// ReadBalance reads a file that doesn't parse as no history: it is
	// kept aside before it is written over, and not written over when it
	// can't be
	if lastgood.KeepUnparsed(path, lastgood.Into[BalanceTable]) != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = writeFileAtomic(path, b)
}

var balanceNum = lazyre.New(`-?\d[\d,]*(?:\.\d+)?`)

// BalanceNumber is the amount a balance as a vendor tells it holds: "$12.34",
// "¥1,024.50", "CNY 8", "12.3k credits". A share ("45%"), or text with no
// number, is none.
func BalanceNumber(s string) (float64, bool) {
	if strings.Contains(s, "%") {
		return 0, false
	}
	loc := balanceNum.FindStringIndex(s)
	if loc == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(s[loc[0]:loc[1]], ",", ""), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	switch rest := strings.TrimSpace(s[loc[1]:]); {
	case strings.HasPrefix(rest, "k") || strings.HasPrefix(rest, "K"):
		n *= 1e3
	case strings.HasPrefix(rest, "M"):
		n *= 1e6
	}
	return n, true
}

// addBalancePoint puts n after pts, the last moved to it when near, or in
// a run of the same amount.
func addBalancePoint(pts []BalancePoint, n BalancePoint) []BalancePoint {
	k := len(pts)
	if k > 0 && !n.At.After(pts[k-1].At) {
		return pts
	}
	if k >= 2 {
		p1, p2 := pts[k-2], pts[k-1]
		flat := n.Amount == p2.Amount && p2.Amount == p1.Amount
		// a top-up, or the first spending after one, keeps its point
		if flat || n.At.Sub(p1.At) < balanceHistGap && n.Amount <= p2.Amount && p2.Amount <= p1.Amount {
			pts[k-1] = n
			return pts
		}
	}
	return append(pts, n)
}

// balancePointsOf is the points q's balance makes, by the key each is kept
// under, if it is one to keep: one under the card's key, or, told in
// several currencies, one for each under the card's key and the currency.
func balancePointsOf(q BalanceSample, now time.Time) map[string]BalancePoint {
	// an estimate counted down from a balance typed is no reading
	if q.Error != "" || q.AsOf != nil || q.HasEstimate || q.Provider == "" || q.Balance == "" || q.HasBalanceParts {
		return nil
	}
	at := now
	if q.ReadAt != nil && !q.ReadAt.After(now) {
		at = *q.ReadAt
	}
	at = at.UTC().Truncate(time.Second)
	key := Key(q.Provider, q.User)
	if cs := BalanceCurrencies(q.Balance); cs != nil {
		out := map[string]BalancePoint{}
		for _, c := range cs {
			out[CurrencyKey(key, c.Sign)] = BalancePoint{At: at, Amount: c.N}
		}
		return out
	}
	n, ok := BalanceNumber(q.Balance)
	if !ok {
		return nil
	}
	return map[string]BalancePoint{key: {At: at, Amount: n}}
}

// CurrencyAmount is one amount of a balance told in several currencies:
// its sign as shown ("$", "CNY ") and its number.
type CurrencyAmount struct {
	Sign string
	N    float64
}

var currencyPart = lazyre.New(`^([^\d-]+?)(-?\d[\d,]*(?:\.\d+)?)$`)

// BalanceCurrencies is a balance's amounts when it is told in several
// currencies, each a sign and a number, apart by " · " ("$11.12 · ¥-0.05"),
// in the order shown; nil for one amount,
// or for anything else ("$3 · 2 keys", the same sign twice).
func BalanceCurrencies(s string) []CurrencyAmount {
	parts := strings.Split(s, " · ")
	if len(parts) < 2 {
		return nil
	}
	var out []CurrencyAmount
	seen := map[string]bool{}
	for _, p := range parts {
		m := currencyPart.FindStringSubmatch(strings.TrimSpace(p))
		if m == nil {
			return nil
		}
		sign := strings.TrimSpace(m[1])
		n, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
		if sign == "" || seen[sign] || err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil
		}
		seen[sign] = true
		out = append(out, CurrencyAmount{Sign: m[1], N: n})
	}
	return out
}

// CurrencyKey is where one currency of a card's balance is kept.
func CurrencyKey(key, sign string) string { return key + "|" + strings.TrimSpace(sign) }

// NoteBalance records each card's balance under dir and returns a parallel
// slice of computed BalanceTrend pointers (nil for cards with no trend).
func NoteBalance(dir string, qs []BalanceSample, now time.Time) []*BalanceTrend {
	balanceHistMu.Lock()
	defer balanceHistMu.Unlock()
	path := BalancePath(dir)
	var h BalanceTable
	changed := false
	for _, q := range qs {
		pts := balancePointsOf(q, now)
		if len(pts) > 0 && h == nil {
			h = readBalanceLocked(dir)
		}
		if card := Key(q.Provider, q.User); len(pts) > 1 && len(h[card]) > 0 {
			// the card's own line, kept before its currencies were told
			// apart, took whichever came first in a read and can't be
			// split again: it goes
			delete(h, card)
			changed = true
		}
		for key, p := range pts {
			before := h[key]
			k := len(before)
			var last BalancePoint
			if k > 0 {
				last = before[k-1]
			}
			after := addBalancePoint(before, p)
			if len(after) != k || k > 0 && after[k-1] != last {
				changed = true
			}
			h[key] = after
		}
	}
	if changed {
		cut := now.Add(-balanceHistKept)
		for key, pts := range h {
			i, _ := slices.BinarySearchFunc(pts, cut, func(p BalancePoint, t time.Time) int { return p.At.Compare(t) })
			pts = pts[i:]
			if len(pts) > balanceHistMax {
				pts = pts[len(pts)-balanceHistMax:]
			}
			if len(pts) == 0 {
				delete(h, key)
			} else {
				h[key] = slices.Clip(pts)
			}
		}
		writeBalanceLocked(dir, h)
	}
	trends := make([]*BalanceTrend, len(qs))
	for i, q := range qs {
		if q.Balance == "" || q.HasBalanceParts || q.HasEstimate {
			continue
		}
		if h == nil {
			h = balanceHistShared(path) // read only from here on
		}
		key := Key(q.Provider, q.User)
		cs := BalanceCurrencies(q.Balance)
		if cs != nil {
			key = CurrencyKey(key, cs[0].Sign)
		}
		trends[i] = ComputeBalanceTrend(h[key], now)
		if cs != nil && trends[i] != nil {
			trends[i].Currency = cs[0].Sign
		}
	}
	return trends
}

// ComputeBalanceTrend computes pts' burn-rate trend at now, returning nil
// when fewer than two points fall within balanceShowSpan.
func ComputeBalanceTrend(pts []BalancePoint, now time.Time) *BalanceTrend {
	i, _ := slices.BinarySearchFunc(pts, now.Add(-balanceShowSpan), func(p BalancePoint, t time.Time) int { return p.At.Compare(t) })
	shown := slices.Clone(pts[i:])
	if len(shown) < 2 {
		return nil
	}
	tr := &BalanceTrend{Points: shown}
	// the points since the last top-up, within balanceFitSpan
	j := len(shown) - 1
	for j > 0 && shown[j-1].Amount >= shown[j].Amount && now.Sub(shown[j-1].At) <= balanceFitSpan {
		j--
	}
	fit := shown[j:]
	if len(fit) < balanceFitPoints || fit[len(fit)-1].At.Sub(fit[0].At) < balanceFitMin {
		return tr
	}
	// least squares, time in days from the fit's first point
	t0 := fit[0].At
	var sx, sy, sxx, sxy float64
	for _, p := range fit {
		x := p.At.Sub(t0).Hours() / 24
		sx, sy, sxx, sxy = sx+x, sy+p.Amount, sxx+x*x, sxy+x*p.Amount
	}
	n := float64(len(fit))
	den := n*sxx - sx*sx
	if den <= 0 {
		return tr
	}
	slope := (n*sxy - sx*sy) / den
	icept := (sy - slope*sx) / n
	from := t0
	xNow := now.Sub(t0).Hours() / 24
	tr.FitFrom, tr.FitStart, tr.FitNow = &from, round4(icept), round4(icept+slope*xNow)
	tr.PerDay = round4(-slope)
	if slope < 0 {
		days := -icept / slope // where the line meets zero
		out := t0.Add(time.Duration(days * 24 * float64(time.Hour)))
		if out.Before(now) {
			out = now
		}
		if out.Sub(now) <= balanceRunsOutMax {
			out = out.UTC().Truncate(time.Second)
			tr.RunsOut = &out
		}
	}
	return tr
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
