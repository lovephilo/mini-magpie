package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func setGatewaySourceMappings(t *testing.T, mapping map[string]string) {
	t.Helper()
	cfg := settings.Load()
	cfg.ClientAgents = mapping
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func requireGatewaySources(t *testing.T, s GatewaySession, want ...string) {
	t.Helper()
	if !slices.Equal(s.Sources, want) || !slices.Equal(s.RecordingAgents(), want) {
		t.Fatalf("%s|%s: sources %q, recording agents %q, want %q", s.Agent, s.ID, s.Sources, s.RecordingAgents(), want)
	}
}

func TestGatewaySessionRecordingSourcesFollowMappings(t *testing.T) {
	resetUsageTest(t)
	at := time.Now().Add(-time.Hour)
	for i, agent := range []string{"ZBridge/1.0", "a-bridge/2.0", "pi", "ZBridge/2.0"} {
		Append(Record{Time: at.Add(time.Duration(i) * time.Minute), Agent: agent, Session: "shared", Provider: "p", Model: "m", Input: i + 1, Status: 200})
	}
	Append(Record{Time: at, Agent: "ignored", Session: "shared", Provider: "p", Model: "m", Input: 100, Status: 200, Source: SourceReported})
	Append(Record{Time: at, Agent: "ignored", Session: "shared", Provider: "p", Model: "m", Input: 100, Status: 400, Rejected: true})

	before := GatewaySessions(time.Time{}, nil) // warm the projection before changing settings
	if len(before) != 3 {
		t.Fatalf("before mapping: %d sessions, want 3", len(before))
	}
	for _, s := range before {
		if got := s.RecordingAgents(); !slices.Equal(got, []string{s.Agent}) {
			t.Fatalf("before mapping %s: recording agents %q", s.Agent, got)
		}
	}

	setGatewaySourceMappings(t, map[string]string{"zbridge": "pi", "a-bridge": "pi", "ignored": "pi"})
	got := GatewaySessions(time.Time{}, nil)
	if len(got) != 1 || got[0].Agent != "pi" || got[0].ID != "shared" || got[0].Input != 10 || got[0].Answered != 4 {
		t.Fatalf("mapped projection: %+v", got)
	}
	requireGatewaySources(t, got[0], "ZBridge", "a-bridge", "pi")
	iterated := 0
	EachGatewaySession(nil, func(s GatewaySession) bool {
		iterated++
		requireGatewaySources(t, s, "ZBridge", "a-bridge", "pi")
		return true
	})
	if iterated != 1 {
		t.Fatalf("iterator returned %d sessions, want 1", iterated)
	}
	byID, ok := GatewaySessionByID("pi", "shared", nil)
	if !ok {
		t.Fatal("mapped session missing by ID")
	}
	requireGatewaySources(t, byID, "ZBridge", "a-bridge", "pi")
	byID.Sources[0] = "changed"
	requireGatewaySources(t, GatewaySessions(time.Time{}, nil)[0], "ZBridge", "a-bridge", "pi")
	if got := GatewaySessions(time.Time{}, map[string]bool{"pi|shared": true}); len(got) != 0 {
		t.Fatalf("native exclusion changed: %+v", got)
	}
	encoded, err := json.Marshal(got[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["Sources"]; ok {
		t.Fatalf("sources exposed in JSON: %s", encoded)
	}
	if _, ok := fields["sources"]; ok {
		t.Fatalf("sources exposed in JSON: %s", encoded)
	}

	setGatewaySourceMappings(t, nil)
	after := GatewaySessions(time.Time{}, nil)
	if len(after) != 3 {
		t.Fatalf("after removing mapping: %d sessions, want 3", len(after))
	}
	for _, s := range after {
		requireGatewaySources(t, s, s.Agent)
	}
	// A previously returned projection remains a snapshot after a settings change.
	requireGatewaySources(t, got[0], "ZBridge", "a-bridge", "pi")
}

func TestGatewaySessionRecordingAgentsFallback(t *testing.T) {
	for _, s := range []GatewaySession{{Agent: "pi"}, {Agent: "pi", Sources: []string{}}} {
		if got := s.RecordingAgents(); !slices.Equal(got, []string{"pi"}) {
			t.Fatalf("legacy session recording agents = %q, want [pi]", got)
		}
	}
}

func TestGatewaySessionRecordingSourcesFollowWindows(t *testing.T) {
	resetUsageTest(t)
	setGatewaySourceMappings(t, map[string]string{"zbridge": "pi", "a-bridge": "pi", "boundary": "pi"})
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	for _, r := range []struct {
		agent string
		at    time.Time
		input int
	}{
		{"ZBridge/1.0", day.AddDate(0, 0, -2).Add(8 * time.Hour), 1},
		{"pi", day.AddDate(0, 0, -1).Add(8 * time.Hour), 2},
		{"Boundary/1.0", day, 16},
		{"a-bridge/1.0", day.Add(10 * time.Hour), 4},
		{"pi", day.Add(13 * time.Hour), 8},
	} {
		Append(Record{Time: r.at, Agent: r.agent, Session: "shared", Provider: "p", Model: "m", Input: r.input, Status: 200})
	}
	for _, test := range []struct {
		name  string
		since time.Time
		want  []string
		input int
	}{
		{"all", time.Time{}, []string{"Boundary", "ZBridge", "a-bridge", "pi"}, 31},
		{"whole days", day.AddDate(0, 0, -1), []string{"Boundary", "a-bridge", "pi"}, 30},
		{"today", day, []string{"Boundary", "a-bridge", "pi"}, 28},
		{"part of day", day.Add(12 * time.Hour), []string{"pi"}, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, _ := GatewaySessionWindow(test.since)
			if len(got) != 1 || got[0].Input != test.input {
				t.Fatalf("window since %v: %+v", test.since, got)
			}
			requireGatewaySources(t, got[0], test.want...)
		})
	}
}

func TestGatewaySessionRecordingSourcesCountedOn(t *testing.T) {
	pageHome(t)
	settleLogClock(t)
	setGatewaySourceMappings(t, map[string]string{"zbridge": "pi", "a-bridge": "pi"})
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(Path())
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for range logBlockRows - 1 {
		if err := enc.Encode(Record{Time: day.AddDate(0, 0, -1).Add(10 * time.Hour), Agent: "ZBridge/1.0", Session: "shared", Provider: "p", Model: "m", Input: 1, Status: 200}); err != nil {
			f.Close()
			t.Fatal(err)
		}
	}
	if err := enc.Encode(Record{Time: day.AddDate(0, 0, -1).Add(11 * time.Hour), Agent: "pi", Session: "shared", Provider: "p", Model: "m", Input: 1, Status: 200}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := enc.Encode(Record{Time: day.Add(8 * time.Hour), Agent: "pi", Session: "shared", Provider: "p", Model: "m", Input: 1, Status: 200}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	old := GatewaySessions(time.Time{}, nil)
	if len(old) != 1 {
		t.Fatalf("initial projection: %+v", old)
	}
	requireGatewaySources(t, old[0], "ZBridge", "pi")
	if cap(old[0].Sources) != len(old[0].Sources) {
		t.Fatal("source slice has spare capacity shared by callers")
	}
	appended := append(old[0].Sources, "mine")
	appended[0] = "changed"
	requireGatewaySources(t, old[0], "ZBridge", "pi")
	beforeFolds := gatewayFolds
	Append(Record{Time: day.Add(10 * time.Hour), Agent: "ZBridge/2.0", Session: "shared", Provider: "p", Model: "m", Input: 4, Status: 200})
	Append(Record{Time: day.Add(11 * time.Hour), Agent: "a-bridge/1.0", Session: "shared", Provider: "p", Model: "m", Input: 2, Status: 200})
	got := GatewaySessions(time.Time{}, nil)
	if gatewayFolds == beforeFolds {
		t.Fatal("projection did not reuse a cached prefix")
	}
	if len(got) != 1 || got[0].Input != logBlockRows+7 {
		t.Fatalf("incremental projection: %+v", got)
	}
	requireGatewaySources(t, got[0], "ZBridge", "a-bridge", "pi")
	requireGatewaySources(t, old[0], "ZBridge", "pi")
	oldWindow, ok := gatewaySessionFrom(old[0], day.Format(time.DateOnly))
	if !ok {
		t.Fatal("old projection lost its current-day requests")
	}
	requireGatewaySources(t, oldWindow, "pi")
	fresh, _ := buildGatewaySessions(readLogSnapshot(), time.Time{}, nil, provider.UsageAlias())
	if !reflect.DeepEqual(got, fresh) {
		t.Fatalf("incremental and full projections differ:\n%+v\n%+v", got, fresh)
	}
}

func TestGatewaySessionRecordingSourcesFromKeptLog(t *testing.T) {
	pageHome(t)
	settleLogClock(t)
	setGatewaySourceMappings(t, map[string]string{"zbridge": "pi", "a-bridge": "pi"})
	t.Cleanup(restartLog)
	restartLog()
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(Path())
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for i := range 2*logBlockRows + 1 {
		agent := []string{"ZBridge/1.0", "a-bridge/2.0"}[i%2]
		if err := enc.Encode(Record{Time: time.Now(), Agent: agent, Session: "shared", Provider: "p", Model: "m", Input: 1, Status: 200}); err != nil {
			f.Close()
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	first := GatewaySessions(time.Time{}, nil)
	if len(first) != 1 {
		t.Fatalf("before restart: %+v", first)
	}
	requireGatewaySources(t, first[0], "ZBridge", "a-bridge")
	loaded := 0
	logDiskLoaded = func(n int) { loaded = n }
	t.Cleanup(func() { logDiskLoaded = nil })
	restartLog()
	got := GatewaySessions(time.Time{}, nil)
	if loaded == 0 {
		t.Fatal("restart did not read the existing packed log cache")
	}
	if len(got) != 1 || got[0].Input != 2*logBlockRows+1 {
		t.Fatalf("from kept log: %+v", got)
	}
	requireGatewaySources(t, got[0], "ZBridge", "a-bridge")
}
