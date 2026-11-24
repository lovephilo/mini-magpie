package gateway

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/observability"
	"github.com/lovephilo/mini-magpie/internal/gwmw"
	"github.com/lovephilo/mini-magpie/internal/maskrec"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Package-internal bridge to internal/gateway/observability preserving
// gateway's live token-rate learning, session speed curves, recent candidate
// speed tracking, request-log shaping, serving-lock coordination, agent
// turn-done tracking, runtime profiles (CPU/heap/goroutines), idle memory
// release, held-request reports, traffic counters, masking telemetry, and
// live reply tracking.
type (
	Speed          = observability.Speed
	TurnEnd        = observability.TurnEnd
	CPUStats       = observability.CPUStats
	HeapStats      = observability.HeapStats
	GoroutineStats = observability.GoroutineStats
	Traffic        = observability.Traffic
	Masked         = observability.Masked
	curveMeter     = observability.CurveMeter
	toolScan       = observability.ToolScan
	turns          = observability.Turns
	speedRec       = observability.SpeedRec
	idleMemory     = observability.IdleMemory
	heldStack      = observability.HeldStack
	traffic        = observability.TrafficCounter
	upBytes        = observability.UpBytes
	maskHits       = observability.MaskHits
	liveRow        = observability.LiveRow
)

const (
	CPUPath              = observability.CPUPath
	CPUStatsHeader       = observability.CPUStatsHeader
	CPUSeconds           = observability.CPUSeconds
	CPUMinSeconds        = observability.CPUMinSeconds
	CPUMaxSeconds        = observability.CPUMaxSeconds
	HeapPath             = observability.HeapPath
	HeapStatsHeader      = observability.HeapStatsHeader
	GoroutinesPath       = observability.GoroutinesPath
	GoroutineStatsHeader = observability.GoroutineStatsHeader

	liveRateMin   = observability.LiveRateMin
	curveSpan     = observability.CurveSpan
	curveForget   = observability.CurveForget
	curveRound    = observability.CurveRound
	speedHalfLife = observability.SpeedHalfLife
	speedStale    = observability.SpeedStale
	turnStale     = observability.TurnStale
	idleRelease   = observability.IdleRelease
	heldKept      = observability.HeldKept
)

var (
	liveRates    = observability.LiveRates
	cpuRecording = &observability.CPURecording
)

// Speeds are the sessions heard in the last curveForget, the most recently
// heard first.
func (s *Server) Speeds() []Speed { return s.curves.Speeds() }

// SetTurnDone installs the callback notified when a long agent turn finishes
// (wired by internal/gui), returning a restore function.
func SetTurnDone(fn func(TurnEnd)) (restore func()) { return observability.SetTurnDone(fn) }

// TurnFolder is the last part of a folder, for a notification.
func TurnFolder(dir string) string { return observability.TurnFolder(dir) }

// SetOnMasked installs the notification observer invoked when masking records
// a redacted request (wired by internal/gui), returning a restore function.
func SetOnMasked(fn func(maskrec.Record)) (restore func()) { return observability.SetOnMasked(fn) }

// HeldDir is the folder the reports of held requests are saved in.
func HeldDir() string { return observability.HeldDir() }

// HeldReport is the saved report named name, for the Routing page.
func HeldReport(name string) (string, error) { return observability.HeldReport(name) }

// Traffic says how many bytes the gateway's requests have sent up to their
// vendors and read back since it started, tries and streams included.
func (s *Server) Traffic() Traffic { return s.traffic.Snapshot() }

func profileConfig() observability.ProfileConfig {
	return observability.ProfileConfig{
		Version: Version,
		Window:  Window,
		WriteError: func(w http.ResponseWriter, proto provider.Protocol, status int, msg string) {
			writeError(w, proto, status, msg)
		},
	}
}

func processCPU() (time.Duration, bool)        { return observability.ProcessCPU() }
func cpuRefused(r *http.Request) string        { return observability.CPURefused(r) }
func heapRefused(r *http.Request) string       { return observability.HeapRefused(r) }
func goroutinesRefused(r *http.Request) string { return observability.GoroutinesRefused(r) }
func profileRefused(r *http.Request, w, c string) string {
	return observability.ProfileRefused(r, w, c)
}

func (s *Server) cpuProfile(w http.ResponseWriter, r *http.Request) {
	observability.ServeCPUProfile(w, r, profileConfig())
}

func (s *Server) heapProfile(w http.ResponseWriter, r *http.Request) {
	observability.ServeHeapProfile(w, r, profileConfig())
}

func (s *Server) goroutineDump(w http.ResponseWriter, r *http.Request) {
	observability.ServeGoroutineDump(w, r, profileConfig())
}

func (s *Server) dumpFirst(next http.Handler) http.Handler {
	return observability.DumpFirst(next, profileConfig)
}

func (s *Server) armRelease(d time.Duration) {
	s.idle.Arm(d, s.inFlight.Load, s.lastDone.Load)
}

func (s *Server) releaseIfResting() {
	s.idle.ReleaseIfResting(s.inFlight.Load, s.lastDone.Load)
}

func heldWhere() string                        { return observability.HeldWhere() }
func writeHeld(report string) (string, error)  { return observability.WriteHeld(report) }
func heldStacks() string                       { return observability.HeldStacks() }
func goroutineID() uint64                      { return observability.GoroutineID() }
func heldOwn(gid uint64) heldStack             { return observability.HeldOwn(gid) }
func heldOf(dump string, gid uint64) heldStack { return observability.HeldOf(dump, gid) }

// heldReport is the report of u's request, held for held and stopped.
func (s *Server) heldReport(u *unroutedHold, held time.Duration, status int, who, asked, where string, own heldStack) string {
	bHeld, bRoom, bWhy, bWaiting := bodyRoom.Snapshot()
	s.active.mu.Lock()
	n := len(s.active.m)
	s.active.mu.Unlock()
	return observability.FormatHeldReport(observability.HeldReportParams{
		Status:      status,
		Version:     Version,
		Serves:      Serves,
		Method:      u.r.Method,
		Path:        u.r.URL.Path,
		Model:       asked,
		Agent:       who,
		Held:        held,
		Where:       where,
		Waits:       u.waitsSaid(),
		BodyRead:    u.bodySaid(),
		BodyHeld:    bHeld,
		BodyRoom:    bRoom,
		BodyWhy:     bWhy,
		BodyWaiting: bWaiting,
		InFlight:    n,
		Own:         own,
	})
}

// waitsSaid is each kind of known wait the request was in and the time
// spent there, "; " before it, or "" when it was in none.
func (u *unroutedHold) waitsSaid() string {
	u.wmu.Lock()
	defer u.wmu.Unlock()
	if len(u.kinds) == 0 {
		return ""
	}
	now := time.Now()
	parts := make([]string, 0, len(u.kinds))
	for _, k := range u.kinds {
		d := k.spent
		if k.n > 0 {
			d += now.Sub(k.since)
		}
		p := fmt.Sprintf("%s %s", k.kind, d.Round(100*time.Millisecond))
		if k.n > 0 {
			p += " (under way)"
		}
		parts = append(parts, p)
	}
	return "; in " + strings.Join(parts, ", ")
}

func (s *Server) countBytes(ctx context.Context) context.Context {
	return observability.CountBytes(ctx, &s.traffic)
}

func upBytesOf(ctx context.Context) *upBytes      { return observability.UpBytesOf(ctx) }
func sentUp(ctx context.Context, wire, plain int) { observability.SentUp(ctx, wire, plain) }
func wroteSocket(ctx context.Context, n int)      { observability.WroteSocket(ctx, n) }
func toSocket(ctx context.Context)                { observability.ToSocket(ctx) }
func toHTTP(ctx context.Context)                  { observability.ToHTTP(ctx) }
func sentOnSocket(ctx context.Context, only bool) { observability.SentOnSocket(ctx, only) }
func gotDown(ctx context.Context, res *http.Response) *http.Response {
	return observability.GotDown(ctx, res)
}

func upParts(p *Prompt, u *upBytes) *usage.UpParts {
	if p == nil {
		return nil
	}
	return observability.UpParts(p.sent.all, p.sent.system, p.sent.tools, p.sent.images, u)
}

func sentOf(h maskHits, body []byte) string { return observability.SentOf(h, body) }
func noteBlocked(h maskHits)                { observability.NoteBlocked(h) }
func snipsOf(sent string, hits []gwmw.Hit) map[string]string {
	return observability.SnipsOf(sent, hits)
}

func noteMasked(r *http.Request, what string, h maskHits, sent string, route int64, prov, model string) *Masked {
	agent, session := "", ""
	if r != nil {
		agent, session = callerOf(r).agent, sessionOf(r.Header)
	}
	return observability.NoteMasked(agent, session, what, h, sent, route, prov, model)
}

func noteMaskedUntil(r *http.Request, what string, h maskHits, sent string, route int64, prov, model string) (*Masked, func(prov, model string)) {
	agent, session := "", ""
	if r != nil {
		agent, session = callerOf(r).agent, sessionOf(r.Header)
	}
	return observability.NoteMaskedUntil(agent, session, what, h, sent, route, prov, model)
}

func noteChecked(r *http.Request, whole bool, h maskHits) {
	if !redactionWantedFor(r.Context()) {
		return
	}
	maskrec.Checked(callerOf(r).agent, !whole, h.N > 0 || len(h.Hits) > 0)
}

// liveBegin starts counting f's reply, from is the agent's protocol, which
// decides what its content is. A request not counted in flight (the
// gateway's own) has no route to tell, and is not counted.
func liveBegin(f *inflight, model string, from provider.Protocol) *liveRow {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	tr, curves := f.tr, f.curves
	f.mu.Unlock()
	var onUpdate func(bytes, contentAt int64, estimatedTokens int)
	if tr != nil {
		onUpdate = func(bytes, contentAt int64, estimatedTokens int) {
			if rt := f.route.Load(); rt != nil {
				tr.liveBytes(rt, bytes, contentAt, estimatedTokens)
			}
		}
	}
	l := observability.NewLiveRow(f.agent, f.session, model, from, curves, onUpdate)
	f.live.Store(l)
	return l
}

func liveOfInflight(f *inflight) *liveRow {
	if f == nil {
		return nil
	}
	return f.live.Load()
}

func resetRates() { observability.ResetRates() }

func noteSpeed(c candidate, ttft int64, tokens int, w int64, now time.Time) {
	observability.NoteSpeed(c.restID(), ttft, tokens, w, now)
}

func noteTrySpeed(c candidate, t Try, out, reasoning int, now time.Time) {
	observability.NoteTrySpeed(c.restID(), observability.TrySpeed{
		ReasoningHidden: t.ReasoningHidden,
		Millis:          t.Millis,
		TTFT:            t.TTFT,
		FirstText:       t.FirstText,
		Flow:            t.Flow,
		FirstReasoning:  t.FirstReasoning,
	}, out, reasoning, now)
}

func speedOf(c candidate, now time.Time) (ttft, tps float64) {
	return observability.SpeedOf(c.restID(), now)
}

func forgetSpeeds() { observability.ForgetSpeeds() }

func keepMsg(s string) string        { return observability.KeepMsg(s) }
func requestID(h http.Header) string { return observability.RequestID(h) }
func servingLockPath() string        { return observability.ServingLockPath() }
func holdServing(ctx context.Context, path string, work func()) (release func()) {
	return observability.HoldServing(ctx, path, work)
}

func endpointOf(r *http.Request, from, to provider.Protocol, model string) string {
	return observability.EndpointOf(r, from, to, model, upstreamPath)
}

func failedWith(rec *usage.Record, status int, msg, errType string) {
	observability.FailedWith(rec, status, msg, errType)
}

func canceledAs(rec *usage.Record, status int, msg string) {
	observability.CanceledAs(rec, status, msg)
}

func turnRouteOf(r *Route) observability.TurnRoute {
	dir := r.dirOf
	r.dirOf = nil // the body it holds isn't kept with the route
	return observability.TurnRoute{
		Turn:    r.turn,
		Agent:   r.Agent,
		Session: r.Session,
		Conv:    r.Conv,
		DirOf:   dir,
	}
}

func turnFinal(r *Route) bool {
	return observability.TurnFinal(r.Status, r.Error, r.tools)
}

// agentTurnOf says whether a request is of its agent's turn, with the scan its
// reply goes through when it is: not one the agent makes on the side
// (kind) or a Claude Code subagent's.
func agentTurnOf(r *http.Request, kind string) (bool, *toolScan) {
	if sub, _ := subagentOf(r.Header); kind != "" || sub != "" {
		return false, nil
	}
	return true, observability.NewToolScan(r.Context())
}

// dirOf reads the folder body says its agent works in, when asked.
func dirOf(proto provider.Protocol, body []byte) func() string {
	return func() string {
		return factsOf(proto, body).dir
	}
}
