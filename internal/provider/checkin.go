package provider

// Daily check-ins for plugins that implement auth.checkin (plugin_checkin.go).
// Each account in use is checked in once a Beijing day, except answers that
// wait on the user (captcha, own-app) or provisional answers from before noon
// (rechecked every 30 minutes until claimed or noon). The loop asks for a day
// from settings.CheckinAt on, else as the day turns. A manual press asks the
// vendor again for a done, inactive, or ineligible answer.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

const (
	// checkinEvery is how often the accounts are looked at.
	checkinEvery = 30 * time.Minute
	// checkinRetry is how long a check-in that got no answer waits
	// before it is tried again the same day.
	checkinRetry = 30 * time.Minute
	// checkinSoon is how long a check-in that never reached the vendor
	// waits before it is tried again, doubling each time to checkinRetry.
	checkinSoon = time.Minute
	// checkinHoldMax bounds how long a failure's until holds it (heldUntil).
	checkinHoldMax = 24 * time.Hour
	// checkinSureHour is the Beijing hour from which a done, inactive or
	// ineligible answer is taken as settled for the day.
	checkinSureHour = 12
)

// What came of a day's check-in, CheckinResult.Outcome.
const (
	CheckinClaimed    = "claimed"
	CheckinDone       = "done"
	CheckinIneligible = "ineligible"
	CheckinInactive   = "inactive"
	CheckinFailed     = "failed"
	CheckinCaptcha    = "captcha"
	CheckinOwnApp     = "own-app"
)

// beijing is the day check-ins count in, UTC+8 all year; fixed so it needs no tzdata.
var beijing = time.FixedZone("CST", 8*60*60)

// CheckinDay is the Beijing day ("2006-01-02") t falls on.
func CheckinDay(t time.Time) string { return checkinDay(t) }

func checkinDay(t time.Time) string { return t.In(beijing).Format("2006-01-02") }

// CheckinResult is what came of an account's daily check-in on Day (Beijing):
// the credits it gave and the streak it made, or why none.
type CheckinResult struct {
	User       string    `json:"user,omitempty"`
	Day        string    `json:"day"`
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome"`
	Credit     float64   `json:"credit,omitempty"`
	Streak     int       `json:"streak,omitempty"`
	Msg        string    `json:"msg,omitempty"`
	ValidUntil time.Time `json:"until,omitzero"`
	Offline    bool      `json:"offline,omitempty"`
	Tries      int       `json:"tries,omitempty"`
	By         string    `json:"by,omitempty"`
	Vendor     string    `json:"vendor,omitempty"`
	Asked      bool      `json:"asked,omitempty"`
	Claimed    time.Time `json:"claimed,omitzero"`
	Again      bool      `json:"again,omitempty"`
}

func (r CheckinResult) claimedOn(day string) bool {
	return r.Outcome == CheckinClaimed && r.Day == day || !r.Claimed.IsZero() && checkinDay(r.Claimed) == day
}

func (r CheckinResult) provisional() bool {
	return r.unclaimedAnswer() && r.At.In(beijing).Hour() < checkinSureHour
}

func (r CheckinResult) unclaimedAnswer() bool {
	switch r.Outcome {
	case CheckinDone, CheckinInactive, CheckinIneligible:
		return !r.claimedOn(r.Day)
	}
	return false
}

func (r CheckinResult) shown() CheckinResult {
	r.Again = r.provisional()
	return r
}

// Checked says whether the day's credits are in, claimed now or before.
func (r CheckinResult) Checked() bool {
	return r.Outcome == CheckinClaimed || r.Outcome == CheckinDone
}

func (r CheckinResult) settled(day string, now time.Time, soon bool) bool {
	if h := r.heldUntil(); !soon && now.Before(h) {
		return true
	}
	if r.Day != day || !r.ValidUntil.IsZero() && !now.Before(r.ValidUntil) {
		return false
	}
	return r.Outcome != CheckinFailed || !soon && now.Sub(r.At) < r.retryAfter()
}

func (r CheckinResult) retryAfter() time.Duration {
	if !r.Offline {
		return checkinRetry
	}
	return min(checkinRetry, checkinSoon<<min(r.Tries, 5))
}

func (r CheckinResult) heldUntil() time.Time {
	if r.Outcome != CheckinFailed || !r.ValidUntil.After(r.At.Add(r.retryAfter())) {
		return time.Time{}
	}
	if most := r.At.Add(checkinHoldMax); most.Before(r.ValidUntil) {
		return most
	}
	return r.ValidUntil
}

// readCheckins is what a check-in file at path keeps, by entry. A file not
// there is empty. One that can't be read or parsed is unknown, never empty.
func readCheckins(path string) (map[string]CheckinResult, error) {
	st := map[string]CheckinResult{}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = nil
	case err == nil:
		if err = json.Unmarshal(b, &st); err != nil || st == nil {
			if err == nil {
				err = errors.New("it holds null")
			}
			err = fmt.Errorf("%s doesn't parse (%v): magpie leaves it as it is and checks in no account of it until it does", path, err)
		}
	default:
		err = fmt.Errorf("%s can't be read (%v): magpie leaves it as it is and checks in no account of it until it can", path, err)
	}
	checkinsReadMu.Lock()
	defer checkinsReadMu.Unlock()
	if err != nil {
		if checkinsBad[path] != err.Error() {
			checkinsBad[path] = err.Error()
			log.Printf("check-in: %v", err)
		}
		return maps.Clone(checkinsRead[path]), err
	}
	delete(checkinsBad, path)
	checkinsRead[path] = maps.Clone(st)
	return st, nil
}

var (
	checkinsReadMu sync.Mutex
	checkinsRead   = map[string]map[string]CheckinResult{}
	checkinsBad    = map[string]string{}
)

func wroteCheckins(path string, st map[string]CheckinResult) {
	checkinsReadMu.Lock()
	defer checkinsReadMu.Unlock()
	delete(checkinsBad, path)
	checkinsRead[path] = maps.Clone(st)
}

func shownCheckins(path string) map[string]CheckinResult {
	st, _ := readCheckins(path)
	if st == nil {
		st = map[string]CheckinResult{}
	}
	for k, r := range st {
		st[k] = r.shown()
	}
	return st
}

func checkinFailed(err error) CheckinResult {
	var ne net.Error
	return CheckinResult{Outcome: CheckinFailed, Msg: err.Error(), Offline: errors.As(err, &ne) || unanswered.MatchString(err.Error())}
}

var unanswered = lazyre.New(`\b(ECONNRESET|ECONNREFUSED|ETIMEDOUT|ENOTFOUND|EAI_AGAIN|EHOSTUNREACH|ENETUNREACH|ConnectionRefused|ConnectionClosed|FailedToOpenSocket)\b|Unable to connect|socket connection was closed unexpectedly`)

// WithCheckins marks qs with each plugin account's daily check-in status.
func WithCheckins(qs []SubscriptionQuota) []SubscriptionQuota {
	return pluginCheckinMarks(qs)
}

// LoginCheckins annotates agent's account usage readings with check-in status.
func LoginCheckins(agent string, m map[string]SubscriptionQuota) map[string]SubscriptionQuota {
	if len(m) == 0 {
		return m
	}
	card := loginProvider(Login{Agent: agent})
	if pp, ok := pluginOfAgent(agent); ok {
		card = PluginID(pp.ID)
	}
	users := make([]string, 0, len(m))
	qs := make([]SubscriptionQuota, 0, len(m))
	for u := range m {
		users = append(users, u)
		qs = append(qs, SubscriptionQuota{Provider: card, User: u})
	}
	qs = WithCheckins(qs)
	out := make(map[string]SubscriptionQuota, len(m))
	for i, u := range users {
		q, c := m[u], qs[i]
		q.Checkins, q.CheckinBy, q.Checkin, q.CheckinOff, q.CheckinKey = c.Checkins, c.CheckinBy, c.Checkin, c.CheckinOff, c.CheckinKey
		out[u] = q
	}
	return out
}

type checkinCard struct{ User, card, key string }

func markCheckins(qs []SubscriptionQuota, on []checkinCard, st map[string]CheckinResult, by string) []SubscriptionQuota {
	if len(on) == 0 {
		return qs
	}
	out := slices.Clone(qs)
	off := checkinOff()
	for i, q := range out {
		var mine []checkinCard
		for _, a := range on {
			if a.card == q.Provider {
				mine = append(mine, a)
			}
		}
		var a *checkinCard
		for j := range mine {
			if strings.EqualFold(mine[j].User, q.User) || q.User == "" && len(mine) == 1 {
				a = &mine[j]
				break
			}
		}
		if a == nil {
			continue
		}
		out[i].Checkins, out[i].CheckinBy, out[i].CheckinOff, out[i].CheckinKey = true, by, off[a.key], a.key
		if r, ok := st[a.key]; ok {
			r.User, r.By = a.User, by
			out[i].Checkin = &r
		}
	}
	return out
}

func keepCheckedIn(ctx context.Context, label string, c checkinRunner, on func() bool) {
	t := time.NewTimer(2 * time.Minute)
	defer t.Stop()
	var l checkinLoop
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if on() {
			for _, r := range l.tick(ctx, c) {
				switch {
				case !r.Asked:
				case r.Outcome == CheckinClaimed && r.Streak == 0:
					log.Printf("%s check-in: %s +%g", label, r.User, r.Credit)
				case r.Outcome == CheckinClaimed:
					log.Printf("%s check-in: %s +%g, a %d-day streak", label, r.User, r.Credit, r.Streak)
				case r.Outcome == CheckinFailed:
					log.Printf("%s check-in: %s: %s", label, r.User, r.Msg)
				default:
					log.Printf("%s check-in: %s: %s", label, r.User, r.Outcome)
				}
			}
		}
		t.Reset(time.Minute)
	}
}

type checkinLoop struct{ last, again time.Time }

func (l *checkinLoop) tick(ctx context.Context, c checkinRunner) []CheckinResult {
	now := c.clock().Round(0)
	if !l.last.IsZero() && now.Sub(l.last) < checkinEvery && checkinDay(now) == checkinDay(l.last) &&
		(l.again.IsZero() || now.Before(l.again)) {
		return nil
	}
	l.last, l.again = now, time.Time{}
	cx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	rs := c.checkinNow(cx, false)
	if g := checkinGate(now); g.After(now) && (l.again.IsZero() || g.Before(l.again)) {
		l.again = g
	}
	for _, r := range rs {
		due := time.Time{}
		if r.Outcome == CheckinFailed {
			due = cmp.Or(r.heldUntil(), r.At.Add(r.retryAfter()))
		}
		if u := r.ValidUntil; u.After(now) && (due.IsZero() || u.Before(due)) {
			due = u
		}
		if !due.IsZero() && (l.again.IsZero() || due.Before(l.again)) {
			l.again = due
		}
	}
	return rs
}

type checkinAcct struct {
	User     string
	On       bool
	key      string
	provider string
	do       func(context.Context) CheckinResult
}

type checkiner struct {
	path     string
	now      func() time.Time
	mu       *sync.Mutex
	by       string
	label    string
	recheck  bool
	accounts func() []checkinAcct
	only     string
}

type checkinRunner interface {
	checkinNow(ctx context.Context, soon bool) []CheckinResult
	clock() time.Time
}

func (c checkiner) clock() time.Time { return c.now() }

func (c checkiner) checkinNow(ctx context.Context, soon bool) []CheckinResult {
	if discoveryOff() {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	day := checkinDay(now)
	st, err := readCheckins(c.path)
	if err != nil {
		return c.unread(now, err)
	}
	var out []CheckinResult
	changed := false
	asked := map[string]bool{}
	off := checkinOff()
	gate := checkinGate(now)
	for _, a := range c.accounts() {
		if !a.On || a.key == "" || asked[a.key] || !c.reaches(a.key, off) {
			continue
		}
		if !soon && leftAlone(a.provider) {
			continue
		}
		asked[a.key] = true
		prev, seen := st[a.key]
		if !soon && (!seen || prev.Day != day) && now.Before(gate) {
			if seen {
				prev.User, prev.By = a.User, c.by
				out = append(out, prev.shown())
			}
			continue
		}
		settled := prev.settled(day, now, soon)
		if soon && prev.unclaimedAnswer() {
			settled = false
		}
		if settled && prev.provisional() && prev.ValidUntil.IsZero() {
			settled = now.Sub(prev.At) < checkinEvery
		}
		if c.recheck {
			waits := prev.Outcome == CheckinCaptcha || prev.Outcome == CheckinOwnApp || now.Before(prev.heldUntil())
			settled = settled && !soon && (waits || now.Sub(prev.At) < checkinEvery)
			if prev.Checked() && !prev.ValidUntil.IsZero() {
				settled = settled && now.Before(prev.ValidUntil)
			}
		}
		if seen && settled {
			prev.User, prev.By = a.User, c.by
			out = append(out, prev.shown())
			continue
		}
		r := a.do(ViaLogin(ctx, a.provider, a.User))
		r.Day, r.At = day, now
		if r.Offline && seen && prev.Day == day && prev.Offline {
			r.Tries = prev.Tries + 1
		}
		switch {
		case r.Outcome == CheckinClaimed:
			r.Claimed = now
		case seen && prev.claimedOn(day):
			r.Claimed = cmp.Or(prev.Claimed, prev.At)
		}
		st[a.key], changed = r, true
		r.User, r.By, r.Asked = a.User, c.by, true
		out = append(out, r.shown())
	}
	if changed {
		if b, err := json.MarshalIndent(st, "", "  "); err == nil {
			if err := writePrivate(c.path, append(b, '\n')); err != nil {
				log.Printf("%s check-in: %v", c.label, err)
			} else {
				wroteCheckins(c.path, st)
			}
		}
	}
	return out
}

func checkinGate(now time.Time) time.Time {
	t := now.In(beijing)
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, beijing)
	h, m, ok := settings.Clock(settings.Shared().CheckinAt)
	if !ok {
		return start
	}
	l := start.In(now.Location())
	at := time.Date(l.Year(), l.Month(), l.Day(), h, m, 0, 0, l.Location())
	if at.Before(start) {
		at = time.Date(l.Year(), l.Month(), l.Day()+1, h, m, 0, 0, l.Location())
	}
	if !at.Before(start.AddDate(0, 0, 1)) {
		return start
	}
	return at
}

func (c checkiner) unread(now time.Time, err error) []CheckinResult {
	var out []CheckinResult
	listed := map[string]bool{}
	off := checkinOff()
	for _, a := range c.accounts() {
		if !a.On || a.key == "" || listed[a.key] || !c.reaches(a.key, off) {
			continue
		}
		listed[a.key] = true
		out = append(out, CheckinResult{User: a.User, By: c.by, Day: checkinDay(now), At: now, Outcome: CheckinFailed, Msg: err.Error()})
	}
	return out
}

func (c checkiner) reaches(key string, off map[string]bool) bool {
	if c.only != "" {
		return key == c.only
	}
	return !off[key]
}

func checkinOff() map[string]bool {
	off := map[string]bool{}
	for _, k := range settings.Load().CheckinOff {
		off[k] = true
	}
	return off
}

// CheckinAccount is an account a daily check-in reaches, for Settings.
type CheckinAccount struct {
	Key  string `json:"key"`
	By   string `json:"by"`
	User string `json:"user"`
	On   bool   `json:"on"`
}

// CheckinAccounts lists all enabled plugin accounts with daily check-in support.
func CheckinAccounts() []CheckinAccount {
	cs := checkiners()
	off := checkinOff()
	var out []CheckinAccount
	seen := map[string]bool{}
	for _, c := range cs {
		var mine []CheckinAccount
		for _, a := range c.accounts() {
			if !a.On || a.key == "" || seen[c.by+"\x00"+a.key] {
				continue
			}
			seen[c.by+"\x00"+a.key] = true
			mine = append(mine, CheckinAccount{Key: a.key, By: c.by, User: a.User, On: !off[a.key]})
		}
		sort.SliceStable(mine, func(i, j int) bool { return mine[i].User < mine[j].User })
		out = append(out, mine...)
	}
	return out
}

func checkiners() []checkiner {
	cs, _ := namedCheckiners()
	return cs
}

func namedCheckiners() ([]checkiner, []string) {
	ps := pluginCheckinProviders()
	cs := make([]checkiner, 0, len(ps))
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		cs = append(cs, p.checkiner(time.Now))
		names = append(names, p.Name)
	}
	return cs, names
}

// CheckInAccount checks one account in for today now.
func CheckInAccount(ctx context.Context, by, key string) []CheckinResult {
	if key == "" {
		return nil
	}
	cs, names := namedCheckiners()
	for i, c := range cs {
		if c.by != by {
			continue
		}
		c.only = key
		rs := c.checkinNow(ctx, true)
		for j := range rs {
			if names[i] != "" {
				rs[j].Vendor = names[i]
			}
		}
		return rs
	}
	return nil
}
