package gateway

import (
	"context"
	"net/http"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/observability"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// Package-internal bridge to internal/gateway/observability preserving
// gateway's live token-rate learning, session speed curves, recent candidate
// speed tracking, request-log shaping, serving-lock coordination, and
// agent turn-done tracking.
type (
	Speed      = observability.Speed
	TurnEnd    = observability.TurnEnd
	curveMeter = observability.CurveMeter
	toolScan   = observability.ToolScan
	turns      = observability.Turns
	speedRec   = observability.SpeedRec
)

const (
	liveRateMin   = observability.LiveRateMin
	curveSpan     = observability.CurveSpan
	curveForget   = observability.CurveForget
	curveRound    = observability.CurveRound
	speedHalfLife = observability.SpeedHalfLife
	speedStale    = observability.SpeedStale
	turnStale     = observability.TurnStale
)

var liveRates = observability.LiveRates

// Speeds are the sessions heard in the last curveForget, the most recently
// heard first.
func (s *Server) Speeds() []Speed { return s.curves.Speeds() }

// SetTurnDone installs the callback notified when a long agent turn finishes
// (wired by internal/gui), returning a restore function.
func SetTurnDone(fn func(TurnEnd)) (restore func()) { return observability.SetTurnDone(fn) }

// TurnFolder is the last part of a folder, for a notification.
func TurnFolder(dir string) string { return observability.TurnFolder(dir) }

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
