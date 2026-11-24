package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/gateway/routing"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/routing preserving gateway's
// wall-clock deadlines, Retry-After capping, remote auth-fail throttle,
// key/group routing helpers, side-request deadlines, careful cap refresh,
// offline detection, per-account effort/tier eligibility, persisted limit
// notices, disabled-model checks, gateway key aliases, session metadata,
// and service-tier recording.
type (
	sideTimedOut    = routing.SideTimedOut
	LimitNotice     = routing.LimitNotice
	sessionMetadata = routing.SessionMetadata
)

const (
	authFailBurst    = routing.AuthFailBurst
	authFailRefill   = routing.AuthFailRefill
	carefulNear      = routing.CarefulNear
	carefulWait      = routing.CarefulWait
	tierSentHeader   = routing.TierSentHeader
	tierUnsaidHeader = routing.TierUnsaidHeader
	tierNone         = routing.TierNone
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

func disabledError(id, pat string) string { return routing.DisabledError(id, pat) }
func unknownDisabledError(id string) string {
	return routing.UnknownDisabledError(id)
}
func groupDisabledError(id string, g provider.Group, off []string) string {
	return routing.GroupDisabledError(id, g, off)
}
func modelOff(p provider.Provider, model, id string) (string, bool) {
	return routing.ModelOff(p, model, id)
}
func idOff(id string) (string, bool) { return routing.IDOff(id) }
func refuseOff(w http.ResponseWriter, proto provider.Protocol, id string) bool {
	return routing.RefuseOff(w, proto, id, func(w http.ResponseWriter, proto provider.Protocol, status int, msg string) {
		writeError(w, proto, status, msg)
	})
}
func countOff(w http.ResponseWriter, proto provider.Protocol, id string) bool {
	return routing.CountOff(w, proto, id, func(w http.ResponseWriter, proto provider.Protocol, status int, msg string) {
		writeError(w, proto, status, msg)
	})
}
func codexNativeOff(model string) (string, bool) { return routing.CodexNativeOff(model) }

func aliasRequest(r *http.Request, who access.Identity) *http.Request {
	return routing.AliasRequest(r, who)
}
func aliasNames(r *http.Request, data []map[string]any) { routing.AliasNames(r, data) }

func isTitleKind(kind string) bool       { return routing.IsTitleKind(kind) }
func isCommitKind(kind string) bool      { return routing.IsCommitKind(kind) }
func isDescriptionKind(kind string) bool { return routing.IsDescriptionKind(kind) }
func isSummaryKind(kind string) bool     { return routing.IsSummaryKind(kind) }
func isPredictionKind(kind string) bool  { return routing.IsPredictionKind(kind) }
func requestSessionMetadata(h http.Header, body []byte) sessionMetadata {
	return routing.RequestSessionMetadata(h, body)
}
func metadataOf(body []byte, md *map[string]json.RawMessage) bool {
	return routing.MetadataOf(body, md)
}
func requestCallKind(h http.Header, m sessionMetadata) string {
	return routing.RequestCallKind(h, m, callKind)
}
func titleParentSession(h http.Header, m sessionMetadata, kind string) string {
	return routing.TitleParentSession(h, m, kind, sessionOf(h))
}

func servedTierAt(host, t string) string { return routing.ServedTierAt(host, t) }
func bodyTier(proto provider.Protocol, body []byte) string {
	return routing.BodyTier(proto, body)
}
func topValue(body []byte, key string) gjson.Result { return routing.TopValue(body, key) }
func tierWord(t string) string                      { return routing.TierWord(t) }
func noteWireTier(ctx context.Context, to provider.Protocol, body []byte) {
	routing.NoteWireTier(ctx, to, body)
}
func upstreamTier(b []byte) string { return routing.UpstreamTier(b) }
func stampTier(h http.Header, p provider.Provider, sent string) {
	routing.StampTier(h, p, sent)
}
func tierThere(p provider.Provider, got, passed http.Header) http.Header {
	return routing.TierThere(p, got, passed)
}

// sentThere is the tier a remote magpie's reply says it sent its vendor
// (tierThere); ok false when it said none, as a magpie before it didn't.
func (h *holdWriter) sentThere() (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := h.header.Get(tierSentHeader)
	if v == tierNone {
		return "", true
	}
	return v, v != ""
}

// servedThere is t, the tier a reply from p said, unknown ("") where p is
// a remote magpie whose vendor's "auto"/"default" tell nothing.
func servedThere(w http.ResponseWriter, p provider.Provider, t string) string {
	if t != "auto" && t != "default" || !p.IsRemoteMagpie() {
		return t
	}
	if hw, ok := w.(*holdWriter); ok {
		hw.mu.Lock()
		unsaid := hw.header.Get(tierUnsaidHeader) == "1"
		hw.mu.Unlock()
		if unsaid {
			return ""
		}
	}
	return t
}
