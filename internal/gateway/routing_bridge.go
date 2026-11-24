package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync/atomic"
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
// service-tier recording, concurrency lanes, rolling-minute RPM limiting,
// rate-limit sinking, near-cap serialization, stamped caches, and fast mode.
type (
	sideTimedOut                 = routing.SideTimedOut
	LimitNotice                  = routing.LimitNotice
	sessionMetadata              = routing.SessionMetadata
	Lane                         = routing.Lane
	lanes                        = routing.Lanes
	rpms                         = routing.RPMS
	errRPM                       = routing.ErrRPM
	sinking                      = routing.Sinking
	nearCaps                     = routing.NearCaps
	turnSpends                   = routing.TurnSpends
	stamped[K comparable, V any] = routing.Stamped[K, V]
)

const (
	authFailBurst    = routing.AuthFailBurst
	authFailRefill   = routing.AuthFailRefill
	carefulNear      = routing.CarefulNear
	carefulWait      = routing.CarefulWait
	tierSentHeader   = routing.TierSentHeader
	tierUnsaidHeader = routing.TierUnsaidHeader
	tierNone         = routing.TierNone
	laneRecheck      = routing.LaneRecheck
	nearCapPoints    = routing.NearCapPoints
	maxTurnSpend     = routing.MaxTurnSpend
	phaseQueue       = routing.PhaseQueue
	stampedFor       = routing.StampedFor
	claudeFastBeta   = routing.ClaudeFastBeta
)

var (
	errQueueFull = routing.ErrQueueFull
	errQueueWait = routing.ErrQueueWait
	errMoved     = routing.ErrMoved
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

// Routing mode helpers (routing/key_routing.go).
func routingOf(r string) string { return routing.RoutingOf(r) }
func keepsWeek(r string) bool   { return routing.KeepsWeek(r) }
func goesRound(r string) bool   { return routing.GoesRound(r) }

// Rolling-minute RPM limiting (routing/rpm.go + gateway transport ticket).
func rpmWindow() time.Duration                  { return routing.RPMWindow() }
func rpmSlack() time.Duration                   { return routing.RPMSlack() }
func rpmSpan() time.Duration                    { return routing.RPMSpan() }
func rpmWait(p provider.Provider) time.Duration { return routing.RPMWait(p) }
func setRPMWindow(d time.Duration) func()       { return routing.SetRPMWindow(d) }
func setRPMSlack(d time.Duration) func()        { return routing.SetRPMSlack(d) }
func setRPMLongest(d time.Duration) func()      { return routing.SetRPMLongest(d) }
func setRPMClock(now func() time.Time, timer func(time.Duration) (<-chan time.Time, func() bool)) func() {
	return routing.SetRPMClock(now, timer)
}

type rpmTicket struct {
	l       *rpms
	id      string
	try     bool
	who     string
	limit   int
	longest time.Duration
	paid    atomic.Bool
}

type rpmKey struct{}

func meterWho(p provider.Provider) string {
	switch {
	case p.Account != nil && p.Account.User != "":
		return candidate{p: p}.restKey()
	case p.Account == nil && p.Key != "":
		return candidate{p: p}.who()
	}
	return p.ID
}

func (s *Server) metered(ctx context.Context, p provider.Provider, who string) context.Context {
	limit := p.RPMLimit()
	if limit <= 0 {
		return ctx
	}
	if who == "" {
		who = meterWho(p)
	}
	if t, ok := ctx.Value(rpmKey{}).(*rpmTicket); ok && (t.who == who || t.try && t.id == p.ID) {
		return ctx
	}
	return context.WithValue(ctx, rpmKey{}, &rpmTicket{l: &s.rpms, who: who, limit: limit, longest: rpmWait(p)})
}

func (s *Server) paidFor(ctx context.Context, p provider.Provider, who string) context.Context {
	t := &rpmTicket{l: &s.rpms, id: p.ID, try: true, who: who, limit: p.RPMLimit()}
	t.paid.Store(true)
	return context.WithValue(ctx, rpmKey{}, t)
}

type rpmTransport struct{ next http.RoundTripper }

func (t rpmTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if tk, ok := r.Context().Value(rpmKey{}).(*rpmTicket); ok && !tk.paid.CompareAndSwap(true, false) {
		if _, err := tk.l.Wait(r.Context(), tk.who, tk.limit, tk.longest, notePhase); err != nil {
			if r.Body != nil {
				r.Body.Close()
			}
			var e *errRPM
			if errors.As(err, &e) {
				return nil, fmt.Errorf("%s: %w", tk.who, err)
			}
			return nil, err
		}
	}
	done := upstreamBegins(r, "")
	res, err := t.next.RoundTrip(r)
	done(res, err)
	return res, err
}

// Rate-limit sinking (routing/sink.go).
func sink(key string, now time.Time) { routing.Sink(key, now) }
func unsink(key string)              { routing.Unsink(key) }
func unsinkAll(key string)           { routing.UnsinkAll(key) }
func isSunk(key string) bool         { return routing.IsSunk(key) }
func resetSunk()                     { routing.ResetSunk() }
func sinks(on bool, r string) bool   { return routing.Sinks(on, r) }
func sunkAt(c candidate) (sinking, bool) {
	return routing.SunkAt(c.restID(), c.restKey())
}

func sinkOrder(n int, at func(int) candidate) []int {
	return routing.SinkOrder(n, func(i int) (string, string) {
		c := at(i)
		return c.restID(), c.restKey()
	})
}

func sinkLast(cs []candidate) []candidate {
	if len(cs) < 2 {
		return cs
	}
	idx := sinkOrder(len(cs), func(i int) candidate { return cs[i] })
	out := make([]candidate, len(cs))
	for i, j := range idx {
		out[i] = cs[j]
	}
	return out
}

func sinkPlanned(out []candidate, order []Weighed) ([]candidate, []Weighed) {
	if len(out) < 2 || len(order) < len(out) {
		return out, order
	}
	idx := sinkOrder(len(out), func(i int) candidate { return out[i] })
	cs, ws := make([]candidate, len(out)), make([]Weighed, len(order))
	copy(ws[len(out):], order[len(out):])
	for i, j := range idx {
		cs[i], ws[i] = out[j], order[j]
		markSunk(&ws[i], out[j])
	}
	return cs, ws
}

func markSunk(w *Weighed, c candidate) {
	if s, ok := sunkAt(c); ok {
		at := s.At
		w.Sunk = &at
	}
}

// Near-cap serialization (routing/cap_near.go + gateway candidate helpers).
func setNearChecked(fn func(near bool)) func() { return routing.SetNearChecked(fn) }
func notifyNearChecked(near bool)              { routing.NotifyNearChecked(near) }

func (s *Server) nearCapOf(c candidate, now time.Time) (used, ahead float64, near bool) {
	al, caps, ok := capWatched(c)
	if !ok {
		return 0, 0, false
	}
	used, _ = al.For(c.model, now)
	out, _, turns := s.lanes.Out(c.who())
	ahead = s.turnSpend.Ahead(c.who(), used, turns, s.lanes.InReading(c.who()), out)
	return used, ahead, al.NearCap(c.model, caps, nearCapPoints+ahead, now)
}

func nearCapOf(c candidate, now time.Time, points float64) (float64, bool) {
	al, caps, ok := capWatched(c)
	if !ok || !al.NearCap(c.model, caps, points, now) {
		return 0, false
	}
	used, _ := al.For(c.model, now)
	return used, true
}

func capWatched(c candidate) (provider.Allowance, provider.WindowCaps, bool) {
	a := c.p.Account
	if a == nil {
		return nil, provider.WindowCaps{}, false
	}
	caps := provider.HoldCaps(c.p, a.Agent, a.User)
	if a.Agent == "codex" && freeOnChatGPT(c.model, a.Plan) {
		return nil, provider.WindowCaps{}, false
	}
	if !caps.Holds() {
		return nil, provider.WindowCaps{}, false
	}
	al, ok := allowances(a.UsageAgent())[a.User]
	return al, caps, ok
}

func userCapped(c candidate) bool {
	a := c.p.Account
	return a != nil && c.p.CapsOf(a.User).Holds()
}

func nearCapAgain(ctx context.Context, c candidate, used, ahead float64, waited bool, ended time.Time) {
	now, ok := nearCapOf(c, time.Now(), nearCapPoints+ahead)
	if !ok {
		return
	}
	a := c.p.Account
	at, _, read := usageRead(a.UsageAgent(), a.User)
	spent := !ended.IsZero() && (!read || ended.After(at))
	if !spent && !(waited && now == used) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, carefulWait)
	defer cancel()
	readUsageNow(ctx, a.UsageAgent(), a.User)
}

func (s *Server) showQueued(ctx context.Context, tr *Route) (stop func()) {
	restore := notePhase(ctx, phaseQueue)
	s.trace.update(tr, func(t *Route) {
		if t.Phase == "" {
			t.Phase = phaseQueue
		}
	})
	return func() {
		restore()
		s.trace.update(tr, func(t *Route) {
			if t.Phase == phaseQueue {
				t.Phase = ""
			}
		})
	}
}

// Fast mode and Ultrafast helpers (routing/groupfast.go).
func withFast(proto provider.Protocol, body []byte) []byte { return routing.WithFast(proto, body) }
func withOwnFast(ctx context.Context) context.Context      { return routing.WithOwnFast(ctx) }
func isOwnFast(ctx context.Context) bool                   { return routing.IsOwnFast(ctx) }
func extraUltra(p provider.Provider) bool                  { return routing.ExtraUltra(p) }
func chatNoUltra(p provider.Provider) bool                 { return routing.ChatNoUltra(p) }
func withUltra(ctx context.Context) context.Context        { return routing.WithUltra(ctx) }
func isUltra(ctx context.Context) bool                     { return routing.IsUltra(ctx) }

func fastPick(cands []candidate, pl planned, providerID, model string, ultra bool) {
	for i, c := range cands {
		if c.p.ID == providerID && c.model == model {
			cands[i].fast, cands[i].ultra = true, ultra
		}
	}
	for _, ws := range [][]Weighed{pl.order, pl.left} {
		for i, w := range ws {
			if w.Provider == providerID && w.Model == model {
				ws[i].Fast, ws[i].Ultra = true, ultra
			}
		}
	}
}
