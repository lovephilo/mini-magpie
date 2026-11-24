package observability

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/filelock"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestTokenRatesLearnEstimateAndEvict(t *testing.T) {
	ResetRates()
	t.Cleanup(ResetRates)

	LiveRates.Learn("p", "m", 100, 25)
	if got := LiveRates.Estimate("p", "m", 400); got != 0 {
		t.Fatalf("estimated before LiveRateMin: %d", got)
	}
	LiveRates.Learn("p", "m", 100, 25)
	LiveRates.Learn("p", "m", 200, 50)
	if got := LiveRates.Estimate("p", "m", 400); got != 100 {
		t.Fatalf("Estimate(400) = %d, want 100", got)
	}
	if r, ok := LiveRates.Rate("p", "m"); !ok || math.Abs(r-0.25) > 1e-9 {
		t.Fatalf("Rate = %v, %v; want 0.25, true", r, ok)
	}
	if s, ok := LiveRates.Sample("p", "m"); !ok || s.Seen != 3 || s.Bytes != 400 || s.Output != 100 {
		t.Fatalf("Sample = %+v, %v", s, ok)
	}
}

func TestCurveMeterTracksSpeedAndRounds(t *testing.T) {
	ResetRates()
	t.Cleanup(ResetRates)
	for range LiveRateMin {
		LiveRates.Learn("p", "m", 100, 50)
	}

	var sec atomic.Int64
	sec.Store(1_000_000)
	var m CurveMeter
	m.SetClock(func() time.Time { return time.Unix(sec.Load(), 0) })

	closeReq := m.Open("pi", "s1")
	m.Add("pi", "s1", "p", "m", 200)
	sec.Add(1)
	m.Add("pi", "s1", "p", "m", 200)
	sec.Add(1)
	if got := m.RoundBytes("s1"); got != 400 {
		t.Fatalf("RoundBytes = %d, want 400", got)
	}
	sps := m.Speeds()
	if len(sps) != 1 || !sps[0].Live || !sps[0].Rated || sps[0].Output != 200 || sps[0].Now != 100 {
		t.Fatalf("Speeds = %+v", sps)
	}
	closeReq()
	sec.Add(int64(CurveForget/time.Second) + 1)
	if sps := m.Speeds(); len(sps) != 0 {
		t.Fatalf("stale session not forgotten: %+v", sps)
	}
}

func TestRecentSpeedDecayAndStale(t *testing.T) {
	ForgetSpeeds()
	t.Cleanup(ForgetSpeeds)
	t0 := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	NoteSpeed("p/m", 1000, 100, 1000, t0)
	NoteSpeed("p/m", 4000, 200, 1000, t0.Add(SpeedHalfLife))
	ttft, tps := SpeedOf("p/m", t0.Add(SpeedHalfLife))
	if math.Abs(ttft-3000) > 0.01 || math.Abs(tps-166.6667) > 0.1 {
		t.Fatalf("ttft=%v tps=%v", ttft, tps)
	}
	if ttft, tps := SpeedOf("p/m", t0.Add(SpeedHalfLife+SpeedStale+time.Second)); ttft != 0 || tps != 0 {
		t.Fatalf("stale speed not zero: ttft=%v tps=%v", ttft, tps)
	}
}

func TestReqlogHelpers(t *testing.T) {
	long := strings.Repeat("a", ErrKeep+20)
	if got := KeepMsg("  " + long + "\n"); len([]rune(got)) != ErrKeep+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("KeepMsg len=%d suffix=%q", len([]rune(got)), got[len(got)-4:])
	}

	h := http.Header{"X-Request-Id": {"  req_42  "}}
	if got := RequestID(h); got != "req_42" {
		t.Fatalf("RequestID = %q", got)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	if got := EndpointOf(req, provider.Anthropic, provider.Chat, "m", nil); got != "/v1/messages → /v1/chat/completions" {
		t.Fatalf("EndpointOf = %q", got)
	}
	if got := EndpointOf(req, provider.Anthropic, provider.Gemini, "g", func(p provider.Protocol, m string) string {
		return "/v1beta/models/" + m + ":streamGenerateContent"
	}); got != "/v1/messages → /v1beta/models/g:streamGenerateContent" {
		t.Fatalf("EndpointOf custom = %q", got)
	}

	var rec usage.Record
	FailedWith(&rec, usage.StatusCanceled, usage.AgentCanceled, "")
	if rec.ErrType != usage.CanceledErrType || rec.Error != usage.AgentCanceled {
		t.Fatalf("FailedWith = %+v", rec)
	}
	var obs usage.Record
	CanceledAs(&obs, usage.StatusCanceled, usage.AgentCanceled)
	if obs.ErrType != usage.CanceledErrType {
		t.Fatalf("CanceledAs = %+v", obs)
	}
}

func TestHoldServingWaitsUntilLockReleased(t *testing.T) {
	t.Cleanup(SetServingRetry(10 * time.Millisecond))
	path := filepath.Join(t.TempDir(), ServingLockFile)
	unlock, held := filelock.Lock(path, 0)
	if !held {
		t.Skip("file locks unavailable")
	}
	started := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := HoldServing(ctx, path, func() { started <- struct{}{} })
	defer release()

	select {
	case <-started:
		t.Fatal("work started while lock held by another owner")
	case <-time.After(40 * time.Millisecond):
	}
	unlock()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("work did not start after lock released")
	}
}

func TestTurnsAndToolScan(t *testing.T) {
	ends := make(chan TurnEnd, 2)
	t.Cleanup(SetTurnDone(func(e TurnEnd) { ends <- e }))
	t.Cleanup(SetTurnAfter(func() time.Duration { return time.Minute }))
	t.Cleanup(SetTurnQuiet(20 * time.Millisecond))

	var ts Turns
	t0 := time.Now().Add(-5 * time.Minute)
	r := TurnRoute{Turn: true, Agent: "pi", Session: "s1", DirOf: func() string { return "/tmp/work/proj" }}
	ts.Begin(r, t0)
	ts.End(r, true, t0.Add(2*time.Minute))
	select {
	case e := <-ends:
		if e.Agent != "pi" || e.Session != "s1" || e.Folder != "/tmp/work/proj" || e.Took != 2*time.Minute {
			t.Fatalf("TurnEnd = %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("TurnEnd never fired")
	}

	if got := TurnFolder(`/Users/u/work/proj/`); got != "proj" {
		t.Fatalf("TurnFolder = %q", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	scan := NewToolScan(ctx)
	scan.Add([]byte(`data: {"choices":[{"finish_reason":"tool_calls"}]}`))
	if !scan.Called() || TurnFinal(200, "", scan) {
		t.Fatalf("expected tool call to be non-final")
	}
	cancel()
	cut := NewToolScan(ctx)
	cut.Add([]byte(`data: {"type":"response.output_text.delta","delta":"hi"}`))
	if !cut.Unfinished() || TurnFinal(200, "", cut) {
		t.Fatalf("expected canceled mid-stream to be unfinished")
	}
}
