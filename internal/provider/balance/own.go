package balance

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/fx"
	"github.com/lovephilo/mini-magpie/internal/hook"
)

// OwnBalance is a key's balance as the user typed it: USD left at At, or,
// with CNY set, that many yuan; with Refill, whole again at each refill.
type OwnBalance struct {
	USD float64 `json:"usd,omitempty"`
	// CNY is the amount when it was typed in yuan; USD is then unused.
	CNY    *float64  `json:"cny,omitempty"`
	At     time.Time `json:"at"`
	Refill *Refill   `json:"refill,omitempty"`
	// Expiring is the credit on top of the balance, in its currency, each
	// grant good until a day; none for none.
	Expiring []Expiring `json:"expirings,omitempty"`
}

// MaxExpiring bounds the grants of credit that expires on one key.
const MaxExpiring = 20

// UnmarshalJSON reads b as saved, and a v0.1.3305 balance's single grant
// (`expiring`, an object) as the first of its grants.
func (b *OwnBalance) UnmarshalJSON(data []byte) error {
	type plain OwnBalance
	var v struct {
		plain
		One *Expiring `json:"expiring"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*b = OwnBalance(v.plain)
	if v.One != nil && !slices.Contains(b.Expiring, *v.One) {
		b.Expiring = append([]Expiring{*v.One}, b.Expiring...)
	}
	return nil
}

// Expiring is a grant of credit on a key that is gone after a day: Amount
// (in the balance's currency) as it stood At, spent before the rest of the
// balance, and counted through Until (a date, 2006-01-02), to midnight after
// it in the user's local time.
type Expiring struct {
	Amount float64   `json:"amount"`
	Until  string    `json:"until"`
	At     time.Time `json:"at"`
}

// End is when the credit counts no more: midnight after Until, in loc.
// false when Until is no date.
func (x Expiring) End(loc *time.Location) (time.Time, bool) {
	d, err := time.ParseInLocation(time.DateOnly, x.Until, loc)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, loc), true
}

// Check validates x, returning nil when valid.
func (x Expiring) Check() error {
	if !(x.Amount > 0 && x.Amount <= MaxOwnBalance) {
		return fmt.Errorf("credit that expires is an amount above 0 and up to %d, not %v", MaxOwnBalance, x.Amount)
	}
	if _, ok := x.End(time.UTC); !ok {
		return fmt.Errorf("credit expires on a date (2026-12-31), not %q", x.Until)
	}
	return nil
}

// Amount is the balance typed and its currency, "cny" or "usd".
func (b OwnBalance) Amount() (float64, string) {
	if b.CNY != nil {
		return *b.CNY, "cny"
	}
	return b.USD, "usd"
}

// Refill is when a balance typed is whole again: at midnight, local time,
// on Day of each month (1–31, a month without that day on its last) or of
// each week (1 Monday to 7 Sunday), or each day (Day 0).
type Refill struct {
	Every string `json:"every"`
	Day   int    `json:"day"`
}

// How often a balance typed refills.
const (
	RefillMonth = "month"
	RefillWeek  = "week"
	RefillDay   = "day"
)

// Last is the last refill at or before now, in now's location.
func (r Refill) Last(now time.Time) time.Time {
	y, m, d := now.Date()
	loc := now.Location()
	if r.Every == RefillDay {
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	}
	if r.Every == RefillWeek {
		iso := (int(now.Weekday())+6)%7 + 1
		return time.Date(y, m, d-(iso-r.Day+7)%7, 0, 0, 0, 0, loc)
	}
	t := monthDay(y, m, r.Day, loc)
	if t.After(now) {
		t = monthDay(y, m-1, r.Day, loc)
	}
	return t
}

// Next is the first refill after now, in now's location.
func (r Refill) Next(now time.Time) time.Time {
	l := r.Last(now)
	y, m, d := l.Date()
	if r.Every == RefillDay {
		return time.Date(y, m, d+1, 0, 0, 0, 0, l.Location())
	}
	if r.Every == RefillWeek {
		return time.Date(y, m, d+7, 0, 0, 0, 0, l.Location())
	}
	return monthDay(y, m+1, r.Day, l.Location())
}

func monthDay(y int, m time.Month, day int, loc *time.Location) time.Time {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, loc).Day()
	return time.Date(y, m, min(day, last), 0, 0, 0, 0, loc)
}

// Check validates r, returning nil when valid.
func (r Refill) Check() error {
	switch {
	case r.Every == RefillMonth && r.Day >= 1 && r.Day <= 31:
	case r.Every == RefillWeek && r.Day >= 1 && r.Day <= 7:
	case r.Every == RefillDay && r.Day == 0:
	default:
		return fmt.Errorf("a balance refills each month on a day from 1 to 31, each week on a day from 1 (Monday) to 7 (Sunday), or each day (day 0), not %s %d", r.Every, r.Day)
	}
	return nil
}

// String is r as the CLI takes and shows it: monthly:1, weekly:mon, daily.
func (r Refill) String() string {
	if r.Every == RefillDay {
		return "daily"
	}
	if r.Every == RefillWeek {
		return "weekly:" + strings.ToLower(time.Weekday(r.Day % 7).String()[:3])
	}
	return fmt.Sprintf("monthly:%d", r.Day)
}

// MaxOwnBalance bounds a balance typed by hand, in USD or in yuan.
const MaxOwnBalance = 1_000_000

// Estimate is what a card shows of a balance typed by hand: the amount typed
// (in Currency), when, and what magpie counted spent on the key since (in
// USD), from the last refill when it refills.
type Estimate struct {
	Set      float64        `json:"set"`
	At       time.Time      `json:"at"`
	Spent    float64        `json:"spent"`
	Currency string         `json:"currency,omitempty"`
	Rate     float64        `json:"rate,omitempty"`
	Left     *float64       `json:"left"`
	From     time.Time      `json:"from"`
	Refill   *Refill        `json:"refill,omitempty"`
	Next     *time.Time     `json:"next,omitempty"`
	Expiring []ExpiringLeft `json:"expiring,omitempty"`
	Expired  *time.Time     `json:"expired,omitempty"`
}

// ExpiringLeft is what is left of a grant of credit that expires. Left is
// part of the estimate's Left, not on top of it.
type ExpiringLeft struct {
	Set   float64   `json:"set"`
	At    time.Time `json:"at"`
	Until string    `json:"until"`
	Left  *float64  `json:"left"`
	Ends  time.Time `json:"ends"`
}

var (
	keySpentSlot  hook.Slot[func(keyID string, start time.Time) float64]
	ownNowSlot    hook.Slot[func() time.Time]
	cnyPerUSDSlot hook.Slot[func() (float64, bool)]
)

// SetKeySpent installs the callback (wired by internal/usage) that sums the
// tracked USD spend on keyID since start, returning a restore function.
func SetKeySpent(fn func(keyID string, start time.Time) float64) (restore func()) {
	return keySpentSlot.Set(fn)
}

// SetOwnNow overrides the clock used for manual balance estimates and edits,
// returning a restore function.
func SetOwnNow(fn func() time.Time) (restore func()) {
	return ownNowSlot.Set(fn)
}

// OwnNow returns the current time from the installed clock (default time.Now).
func OwnNow() time.Time {
	if fn, ok := ownNowSlot.Get(); ok {
		return fn()
	}
	return time.Now()
}

// SetCNYPerUSD overrides the USD→CNY FX rate lookup for manual CNY balances,
// returning a restore function.
func SetCNYPerUSD(fn func() (float64, bool)) (restore func()) {
	return cnyPerUSDSlot.Set(fn)
}

func currentCNYPerUSD() (float64, bool) {
	if fn, ok := cnyPerUSDSlot.Get(); ok {
		return fn()
	}
	r, ok := fx.Known()
	return r.CNYPerUSD, ok && r.CNYPerUSD > 0
}

// ComputeEstimate computes what is left of manual balance b for keyID at OwnNow.
func ComputeEstimate(b OwnBalance, keyID string) Estimate {
	now := OwnNow()
	amount, cur := b.Amount()
	e := Estimate{Set: amount, At: b.At, From: b.At}
	if b.Refill != nil {
		r := *b.Refill
		e.Refill = &r
		if l := r.Last(now); l.After(e.From) {
			e.From = l
		}
		next := r.Next(now)
		e.Next = &next
	}
	spent := func(start time.Time) float64 {
		fn, ok := keySpentSlot.Get()
		if !ok || !start.Before(now) {
			return 0
		}
		return fn(keyID, start)
	}
	e.Spent = spent(e.From)
	inCur := func(usd float64) (float64, bool) { return usd, true }
	if cur == "cny" {
		e.Currency = cur
		rate, known := currentCNYPerUSD()
		if known {
			e.Rate = rate
		}
		inCur = func(usd float64) (float64, bool) {
			if usd == 0 {
				return 0, true
			}
			return usd * rate, known
		}
	}
	took, unknown := 0.0, false
	e.Expiring, e.Expired, took, unknown = spendGrants(b.Expiring, e.From, now, spent, inCur)
	if unknown {
		e.Expiring, e.Expired = nil, nil
		return e
	}
	s, ok := inCur(e.Spent)
	if !ok {
		return e
	}
	left := amount - (s - took)
	for _, x := range e.Expiring {
		left += *x.Left
	}
	e.Left = &left
	return e
}

func spendGrants(grants []Expiring, from, now time.Time, spent func(time.Time) float64, inCur func(float64) (float64, bool)) (left []ExpiringLeft, expired *time.Time, took float64, unknown bool) {
	type grant struct {
		x        Expiring
		end      time.Time
		used     float64
		usedFrom float64
	}
	var gs []*grant
	for _, x := range grants {
		if end, ok := x.End(now.Location()); ok {
			gs = append(gs, &grant{x: x, end: end})
		}
	}
	if len(gs) == 0 {
		return nil, nil, 0, false
	}
	slices.SortStableFunc(gs, func(a, c *grant) int {
		if n := a.end.Compare(c.end); n != 0 {
			return n
		}
		return a.x.At.Compare(c.x.At)
	})
	marks := []time.Time{from, now}
	for _, g := range gs {
		marks = append(marks, g.x.At, g.end)
	}
	slices.SortFunc(marks, time.Time.Compare)
	marks = slices.CompactFunc(marks, time.Time.Equal)
	sp := map[int]float64{}
	spentAt := func(i int) float64 {
		v, ok := sp[i]
		if !ok {
			v = spent(marks[i])
			sp[i] = v
		}
		return v
	}
	for i := 0; i+1 < len(marks); i++ {
		a := marks[i]
		if !a.Before(now) {
			break
		}
		var live []*grant
		for _, g := range gs {
			if !g.x.At.After(a) && g.end.After(a) && g.used < g.x.Amount {
				live = append(live, g)
			}
		}
		if len(live) == 0 {
			continue
		}
		s, ok := inCur(spentAt(i) - spentAt(i+1))
		if !ok {
			return nil, nil, 0, true
		}
		for _, g := range live {
			if s <= 0 {
				break
			}
			u := min(s, g.x.Amount-g.used)
			g.used += u
			s -= u
			if !a.Before(from) {
				g.usedFrom += u
			}
		}
	}
	for _, g := range gs {
		took += g.usedFrom
		if g.end.After(now) {
			l := g.x.Amount - g.used
			left = append(left, ExpiringLeft{Set: g.x.Amount, At: g.x.At, Until: g.x.Until, Left: &l, Ends: g.end})
		} else if expired == nil || g.end.After(*expired) {
			end := g.end
			expired = &end
		}
	}
	return left, expired, took, false
}

// OwnText formats an estimated balance for display: "≈$12.34" or "≈¥88.00".
func OwnText(v float64, currency string) string {
	if math.Abs(v) < 0.005 {
		v = 0
	}
	sign := "$"
	if currency == "cny" {
		sign = "¥"
	}
	return fmt.Sprintf("≈%s%.2f", sign, v)
}

// LiveGrants filters out expiring grants that ended before the balance's
// current counting window started.
func LiveGrants(b OwnBalance, now time.Time) []Expiring {
	from := b.At
	if b.Refill != nil {
		if l := b.Refill.Last(now); l.After(from) {
			from = l
		}
	}
	keep := slices.DeleteFunc(slices.Clone(b.Expiring), func(x Expiring) bool {
		end, ok := x.End(now.Location())
		return ok && !end.After(from)
	})
	if len(keep) == 0 {
		return nil
	}
	return keep
}

// CheckOwn validates a typed balance, returning nil when valid.
func CheckOwn(b OwnBalance) error {
	v, _ := b.Amount()
	if !(v >= -MaxOwnBalance && v <= MaxOwnBalance) {
		return fmt.Errorf("a balance is an amount from -%d to %d, in USD or in yuan (¥), not %v", MaxOwnBalance, MaxOwnBalance, v)
	}
	if b.CNY != nil && b.USD != 0 {
		return fmt.Errorf("a balance is in USD or in yuan, not both")
	}
	if len(b.Expiring) > MaxExpiring {
		return fmt.Errorf("a key has at most %d grants of credit that expires, not %d", MaxExpiring, len(b.Expiring))
	}
	for _, x := range b.Expiring {
		if err := x.Check(); err != nil {
			return err
		}
	}
	if b.Refill != nil {
		return b.Refill.Check()
	}
	return nil
}

// ParseExpiring parses credit that expires as the CLI takes it ("20@2026-12-31"
// or "off").
func ParseExpiring(s string) (*Expiring, error) {
	a := strings.TrimSpace(s)
	switch strings.ToLower(a) {
	case "off", "none", "no", "-":
		return nil, nil
	}
	bad := fmt.Errorf("credit that expires is amount@date (20@2026-12-31) or off, not %q", s)
	amount, until, ok := strings.Cut(a, "@")
	if !ok {
		return nil, bad
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(amount), ",", ""), 64)
	if err != nil {
		return nil, bad
	}
	x := Expiring{Amount: v, Until: strings.TrimSpace(until)}
	if err := x.Check(); err != nil {
		return nil, err
	}
	return &x, nil
}

// ParseExpiringDay parses a grant removal selector ("2026-12-31" or
// "20@2026-12-31").
func ParseExpiringDay(s string) (*Expiring, error) {
	a := strings.TrimSpace(s)
	if !strings.Contains(a, "@") {
		x := Expiring{Until: a}
		if _, ok := x.End(time.UTC); !ok {
			return nil, fmt.Errorf("credit to take off is a day (2026-12-31) or amount@day (20@2026-12-31), not %q", s)
		}
		return &x, nil
	}
	x, err := ParseExpiring(a)
	if err != nil || x == nil {
		return nil, fmt.Errorf("credit to take off is a day (2026-12-31) or amount@day (20@2026-12-31), not %q", s)
	}
	return x, nil
}

// ParseOwnBalance parses a manual balance from CLI input ("$20", "¥100",
// "12.5 usd", or "off").
func ParseOwnBalance(amount string) (*OwnBalance, error) {
	a := strings.ToLower(strings.TrimSpace(amount))
	switch a {
	case "off", "none", "no", "-":
		return nil, nil
	}
	neg := strings.HasPrefix(a, "-") && len(a) > 1
	if neg {
		a = strings.TrimSpace(a[1:])
	}
	cny := false
	for _, s := range []string{"¥", "￥", "cny", "rmb"} {
		if strings.HasPrefix(a, s) {
			a, cny = strings.TrimPrefix(a, s), true
		}
	}
	for _, s := range []string{"元", "cny", "rmb", "yuan"} {
		if strings.HasSuffix(a, s) {
			a, cny = strings.TrimSuffix(a, s), true
		}
	}
	if !cny {
		a = strings.TrimSuffix(strings.TrimPrefix(a, "$"), "usd")
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(a), ",", ""), 64)
	if err != nil {
		return nil, fmt.Errorf("a balance is an amount in USD (20, 12.5), in yuan (¥140) or off, not %q", amount)
	}
	if neg {
		if v < 0 {
			return nil, fmt.Errorf("a balance is an amount in USD (20, 12.5), in yuan (¥140) or off, not %q", amount)
		}
		v = -v
	}
	b := OwnBalance{USD: v}
	if cny {
		b = OwnBalance{CNY: &v}
	}
	if err := CheckOwn(b); err != nil {
		return nil, err
	}
	return &b, nil
}

// ParseRefill parses a refill schedule from CLI input ("monthly",
// "monthly:15", "weekly:fri", "daily", or "off").
func ParseRefill(s string) (*Refill, error) {
	a := strings.ToLower(strings.TrimSpace(s))
	switch a {
	case "off", "none", "no", "never", "-":
		return nil, nil
	}
	every, day, _ := strings.Cut(a, ":")
	bad := fmt.Errorf("a refill is monthly[:day 1-31], weekly[:mon…sun], daily or off, not %q", s)
	var r Refill
	switch every {
	case "monthly", "month", "m":
		r = Refill{Every: RefillMonth, Day: 1}
		if day != "" {
			n, err := strconv.Atoi(day)
			if err != nil {
				return nil, bad
			}
			r.Day = n
		}
	case "daily", "day", "d":
		if day != "" {
			return nil, bad
		}
		r = Refill{Every: RefillDay}
	case "weekly", "week", "w":
		r = Refill{Every: RefillWeek, Day: 1}
		if day != "" {
			r.Day = 0
			for i, w := range []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"} {
				if strings.HasPrefix(day, w) || day == strconv.Itoa(i+1) {
					r.Day = i + 1
				}
			}
		}
	default:
		return nil, bad
	}
	if err := r.Check(); err != nil {
		return nil, err
	}
	return &r, nil
}

// NormalOwnBalances normalizes a persisted key->OwnBalance map.
func NormalOwnBalances(m map[string]OwnBalance) map[string]OwnBalance {
	var out map[string]OwnBalance
	for k, b := range m {
		k = strings.ToLower(strings.TrimSpace(k))
		if b.Refill != nil && b.Refill.Check() != nil {
			b.Refill = nil
		}
		b.Expiring = slices.DeleteFunc(slices.Clone(b.Expiring), func(x Expiring) bool { return x.Check() != nil })
		if len(b.Expiring) > MaxExpiring {
			b.Expiring = b.Expiring[:MaxExpiring]
		}
		if len(b.Expiring) == 0 {
			b.Expiring = nil
		}
		if k == "" || CheckOwn(b) != nil {
			continue
		}
		if out == nil {
			out = map[string]OwnBalance{}
		}
		out[k] = b
	}
	return out
}
