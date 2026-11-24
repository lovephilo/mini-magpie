package gateway

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/gateway/routing"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/routing preserving gateway's
// wall-clock deadlines, Retry-After capping, remote auth-fail throttle,
// key/group routing helpers, side-request deadlines, careful cap refresh,
// offline detection, per-account effort/tier eligibility, and persisted
// limit notices.
type (
	sideTimedOut = routing.SideTimedOut
	LimitNotice  = routing.LimitNotice
)

const (
	authFailBurst  = routing.AuthFailBurst
	authFailRefill = routing.AuthFailRefill
	carefulNear    = routing.CarefulNear
	carefulWait    = routing.CarefulWait
)

func onWall(t time.Time) time.Time { return routing.OnWall(t) }

func retryCapped(next http.Handler) http.Handler { return routing.RetryCapped(next) }
func capRetryAfter(h http.Header, now time.Time) { routing.CapRetryAfter(h, now) }
func tooManyAuthFails() (bool, time.Duration)    { return routing.TooManyAuthFails() }
func resetAuthThrottle()                         { routing.ResetAuthThrottle() }
func setAuthThrottleClock(now func() time.Time)  { routing.SetAuthThrottleClock(now) }
func keyRouted(who access.Identity, g provider.Group) provider.Group {
	return routing.KeyRouted(who, g)
}
func emptyGroup(id string) (provider.Group, bool) { return routing.EmptyGroup(id) }
func emptyGroupError(g provider.Group) string     { return routing.EmptyGroupError(g) }
func sideDeadline(ctx context.Context, what string, d, most time.Duration) (context.Context, context.CancelFunc) {
	return routing.SideDeadline(ctx, what, d, most)
}
func sideTimeout(ctx context.Context) (sideTimedOut, bool) { return routing.SideTimeout(ctx) }
func canceled(ctx context.Context) (int, string)           { return routing.Canceled(ctx) }

func usageRead(agent, user string) (time.Time, bool, bool) { return routing.UsageRead(agent, user) }
func readUsageNow(ctx context.Context, agent string, users ...string) bool {
	return routing.ReadUsageNow(ctx, agent, users...)
}
func setUsageRead(fn func(agent, user string) (time.Time, bool, bool)) func() {
	return routing.SetUsageRead(fn)
}
func setReadUsageNow(fn func(ctx context.Context, agent string, users ...string) bool) func() {
	return routing.SetReadUsageNow(fn)
}
func resetCarefulTried() { routing.ResetCarefulTried() }
func carefulDoubt(a *provider.Account, al provider.Allowance, known bool, model string, caps provider.WindowCaps, now time.Time) string {
	return routing.CarefulDoubt(a, al, known, model, caps, now)
}
func readCareful(ctx context.Context, ps []provider.Provider, models []string) {
	routing.ReadCareful(ctx, ps, models, allowances)
}
func carefulOf(p provider.Provider, model string, ms []provider.Member) ([]provider.Provider, []string) {
	return routing.CarefulOf(p, model, ms)
}
func anyCareful(ps []provider.Provider) bool { return routing.AnyCareful(ps) }
func capShare(caps provider.WindowCaps) int  { return routing.CapShare(caps) }

func heardNet()                               { routing.HeardNet() }
func resetOffline()                           { routing.ResetOffline() }
func setHasNetwork(fn func() bool) func()     { return routing.SetHasNetwork(fn) }
func setNearHost(fn func(string) bool) func() { return routing.SetNearHost(fn) }
func otherHosts(p provider.Provider) []string { return routing.OtherHosts(p) }
func offlineFailure(c candidate, status int, body []byte) bool {
	return routing.OfflineFailure(c.p, status, body, proxyDown.Match(body))
}

func resetEffortRefusals() { routing.ResetEffortRefusals() }
func noteEffortRefused(c candidate, e string, takes []string) {
	routing.NoteEffortRefused(c.who(), c.model, e, takes)
}
func takesEffort(c candidate, e string) bool { return routing.TakesEffort(c.who(), c.p, c.model, e) }
func effortMate(left []candidate, c candidate, e string) int {
	return slices.IndexFunc(left, func(x candidate) bool {
		return x.p.Account != nil && x.p.ID == c.p.ID && x.model == c.model && x.effort == c.effort &&
			x.who() != c.who() && takesEffort(x, e)
	})
}
func effortRefused(body []byte, sent string) ([]string, bool) {
	return routing.EffortRefused(body, sent)
}
func modelTakes(c candidate, e string) bool { return routing.ModelTakes(c.p, c.model, e) }
func effortError(c candidate, e string, takes []string, vendor string) string {
	return routing.EffortError(c.label(), c.model, e, takes, vendor)
}
func askedTier(body []byte) string         { return routing.AskedTier(body) }
func takesTier(c candidate, t string) bool { return routing.TakesTier(c.p, c.model, t) }
func tierMate(left []candidate, c candidate, t string) int {
	return slices.IndexFunc(left, func(x candidate) bool {
		if x.p.Account == nil || x.p.ID != c.p.ID || x.model != c.model || x.effort != c.effort || x.who() == c.who() {
			return false
		}
		tiers, ok := x.p.Account.Tiers(x.model)
		return ok && slices.Contains(tiers, t)
	})
}

func limitEnd(r Rest, header http.Header, body []byte, now time.Time) time.Time {
	var end time.Time
	switch r.By {
	case "resets", "retry-after", "window":
		end = r.Until
	}
	if d := max(retryAfterSaid(header, now), resetsNoted(header, now), resetsAt(body, now)); d > 0 {
		if t := now.Add(min(d, longestMonthly)); t.After(end) {
			end = t
		}
	}
	return end
}

func noteLimit(r Rest, header http.Header, body []byte, now time.Time) {
	if r.Key == "" || r.Why != failRate && r.Why != failQuota {
		return
	}
	routing.RecordNotice(LimitNotice{
		Key: r.Key, Why: r.Why, Status: r.Status, Error: r.Error, Rate: r.Rate, Model: r.Model,
		At: now, Until: limitEnd(r, header, body, now),
	}, now)
}

func dropNotice(key string) bool                    { return routing.DropNotice(key) }
func markNoticesDropped()                           { routing.MarkNoticesDropped() }
func saveDropped()                                  { routing.SaveDropped() }
func clearNotice(key string)                        { routing.ClearNotice(key) }
func LimitNoticeOf(key string) (LimitNotice, bool)  { return routing.LimitNoticeOf(key) }
func LimitNoticesUnder(prefix string) []LimitNotice { return routing.LimitNoticesUnder(prefix) }
func saveNotices()                                  { routing.SaveNotices() }
func loadNotices()                                  { routing.LoadNotices() }
func resetNotices(clearLoaded bool)                 { routing.ResetNotices(clearLoaded) }
func setNoticeForTest(key string, n LimitNotice)    { routing.SetNoticeForTest(key, n) }
