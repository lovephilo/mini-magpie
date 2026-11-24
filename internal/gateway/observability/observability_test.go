package observability

import (
	"bytes"
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/filelock"
	"github.com/lovephilo/mini-magpie/internal/gwmw"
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

func TestProfileGuardsTrafficAndMaskingHelpers(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, HeapPath, nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Host = "127.0.0.1:3425"
	if why := HeapRefused(req); why != "" {
		t.Fatalf("local loopback heap request refused: %q", why)
	}
	req.Header.Set("Origin", "http://localhost:3000")
	if why := CPURefused(req); why == "" {
		t.Fatal("browser CPU profile request should be refused")
	}
	rec := httptest.NewRecorder()
	badCPU := httptest.NewRequest(http.MethodGet, CPUPath+"?seconds=999", nil)
	badCPU.RemoteAddr = "127.0.0.1:50000"
	badCPU.Host = "127.0.0.1:3425"
	ServeCPUProfile(rec, badCPU, ProfileConfig{
		WriteError: func(w http.ResponseWriter, _ provider.Protocol, status int, msg string) {
			http.Error(w, msg, status)
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range CPU seconds status = %d, want 400", rec.Code)
	}

	var tc TrafficCounter
	ctx := CountBytes(context.Background(), &tc)
	SentUp(ctx, 100, 120)
	res := GotDown(ctx, &http.Response{Body: io.NopCloser(bytes.NewBufferString("hello"))})
	_, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	snap := tc.Snapshot()
	if snap.Up != 100 || snap.Down != 5 {
		t.Fatalf("Traffic = %+v, want Up=100 Down=5", snap)
	}
	parts := UpParts(1000, 100, 200, 300, UpBytesOf(ctx))
	if parts == nil || *parts != (usage.UpParts{System: 10, Tools: 20, Images: 30}) {
		t.Fatalf("UpParts = %+v", parts)
	}

	var mh MaskHits
	mh.Add(MaskHits{N: 1, Hits: []gwmw.Hit{{Placeholder: "{{KEY_1}}"}}})
	snips := SnipsOf(`{"k":"{{KEY_1}}"}`, mh.Hits)
	if snips["{{KEY_1}}"] != "{{KEY_1}}" {
		t.Fatalf("SnipsOf = %+v", snips)
	}

	var idle IdleMemory
	idle.Rest = 15 * time.Millisecond
	released := make(chan struct{}, 1)
	idle.Release = func() { released <- struct{}{} }
	defer idle.Stop()
	last := time.Now().Add(-time.Second).UnixNano()
	idle.Arm(idle.RestFor(), func() int64 { return 0 }, func() int64 { return last })
	if !idle.Armed() {
		t.Fatal("expected IdleMemory to be armed")
	}
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("IdleMemory did not trigger release")
	}
}
