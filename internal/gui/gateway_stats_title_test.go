package gui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestGatewayStatsRefreshWhenRecordingTitleAppears(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	forgetStats()
	t.Cleanup(func() { sessions.Reset(); forgetStats() })
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const agent, id, title = "title-client", "title-waiting", "newly recorded question"
	at := time.Now().Add(-time.Hour)
	usage.Append(usage.Record{Time: at, Agent: agent, Session: id, Provider: "p", Model: "m", Input: 1, Status: http.StatusOK})
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	get := func() *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions/overview?days=0", nil))
		return w
	}
	if w := get(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), id) {
		t.Fatalf("initial overview: %d %s", w.Code, w.Body)
	}
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: agent, Session: id, Time: at,
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: title}}}); err != nil {
		t.Fatal(err)
	}
	statsMemo.Lock()
	statsMemo.m[0].at = time.Now().Add(-time.Minute)
	statsMemo.Unlock()
	get() // starts the background refresh
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		statsMemo.Lock()
		busy := statsMemo.m[0].busy
		statsMemo.Unlock()
		if !busy {
			if w := get(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), title) {
				t.Fatalf("updated overview: %d %s", w.Code, w.Body)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("stats refresh did not finish")
}

func TestGatewaySessionTitleDoesNotChangeWithStatsRange(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const earlier, later, id = "title-before", "title-today", "title-history"
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{earlier: "pi", later: "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	for _, item := range []struct {
		agent, question string
		at              time.Time
		input           int
	}{
		{earlier, "first question from yesterday", today.Add(-time.Hour), 3},
		{later, "second question today", today.Add(time.Minute), 5},
	} {
		usage.Append(usage.Record{Time: item.at, Agent: item.agent, Session: id, Provider: "p", Model: "m", Input: item.input, Status: http.StatusOK})
		if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: item.agent, Session: id, Time: item.at,
			Input: []sessions.Part{{Role: "user", Kind: "text", Text: item.question}}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ days, input int }{{0, 8}, {1, 5}} {
		got := combinedSessionStats(tc.days).AllSessions()
		if len(got) != 1 || got[0].Input != tc.input || got[0].Title != "first question from yesterday" {
			t.Fatalf("%d-day stats: %+v", tc.days, got)
		}
	}
}
