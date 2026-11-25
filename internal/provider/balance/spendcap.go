package balance

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/dayzone"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// SpendCap is a key's spend cap: USD over Period, which is SpendDay,
// SpendMonth or SpendTotal (in all, counted from Since).
type SpendCap struct {
	USD    float64   `json:"usd"`
	Period string    `json:"period"`
	Since  time.Time `json:"since,omitzero"`
}

// SpendCap period constants: calendar day, calendar month, or cumulative total.
const (
	SpendDay   = "day"
	SpendMonth = "month"
	SpendTotal = "total"
)

// MaxSpendCap bounds a spend cap, in USD.
const MaxSpendCap = 1_000_000

// Window is the period c counts over at now: when it began and when the next
// begins, zero for a cap in all, which never renews.
func (c SpendCap) Window(now time.Time) (start, reset time.Time) {
	home := now.Location()
	loc := dayzone.Shift(home, settings.Shared().DayStart)
	now = now.In(loc)
	y, m, d := now.Date()
	defer func() {
		if c.Period != SpendTotal {
			start, reset = start.In(home), reset.In(home)
		}
	}()
	switch c.Period {
	case SpendMonth:
		return time.Date(y, m, 1, 0, 0, 0, 0, loc), time.Date(y, m+1, 1, 0, 0, 0, 0, loc)
	case SpendTotal:
		return c.Since, time.Time{}
	}
	return time.Date(y, m, d, 0, 0, 0, 0, loc), time.Date(y, m, d+1, 0, 0, 0, 0, loc)
}

// CheckSpendCap validates c, returning nil when valid.
func CheckSpendCap(c SpendCap) error {
	switch c.Period {
	case SpendDay, SpendMonth, SpendTotal:
	default:
		return fmt.Errorf("a spend cap is per %s, per %s or in all (%s), not %q", SpendDay, SpendMonth, SpendTotal, c.Period)
	}
	if !(c.USD > 0 && c.USD <= MaxSpendCap) || math.IsNaN(c.USD) {
		return fmt.Errorf("a spend cap is an amount in USD above 0 and up to %d, not %v", MaxSpendCap, c.USD)
	}
	return nil
}

// ParseSpendCap parses a spend cap from CLI input: USD amount ("20", "$20",
// "12.5") and period (day, month or total, default day); "off" returns nil.
func ParseSpendCap(amount, period string) (*SpendCap, error) {
	a := strings.ToLower(strings.TrimSpace(amount))
	switch a {
	case "off", "none", "no", "-":
		return nil, nil
	}
	usd, err := strconv.ParseFloat(strings.TrimPrefix(a, "$"), 64)
	if err != nil {
		return nil, fmt.Errorf("a spend cap is an amount in USD (20, 12.5) or off, not %q", amount)
	}
	per := strings.ToLower(strings.TrimSpace(period))
	switch per {
	case "", "daily", "a-day", "per-day":
		per = SpendDay
	case "monthly", "a-month", "per-month":
		per = SpendMonth
	case "all", "in-all", "ever":
		per = SpendTotal
	}
	c := SpendCap{USD: usd, Period: per}
	if err := CheckSpendCap(c); err != nil {
		return nil, err
	}
	return &c, nil
}

// NormalSpendCaps normalizes a persisted key->SpendCap map.
func NormalSpendCaps(m map[string]SpendCap) map[string]SpendCap {
	var out map[string]SpendCap
	for k, c := range m {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" || CheckSpendCap(c) != nil {
			continue
		}
		if c.Period != SpendTotal {
			c.Since = time.Time{}
		}
		if out == nil {
			out = map[string]SpendCap{}
		}
		out[k] = c
	}
	return out
}
