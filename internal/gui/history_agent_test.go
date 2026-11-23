package gui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// Kept routes are named again from the current agent declarations, as
// ledger records are. A plugin's User-Agent and id share a card, while Pi
// and an unknown historical client retain their own identities.
func TestKeptRoutesNameTheirAgentAgain(t *testing.T) {
	sandboxHome(t)
	installFixtureAgent(t)
	mux := keptMux(t)
	traceRoutes(mux)
	ctxKept.Lock()
	ctxKept.days, ctxKept.key = map[string]ctxDay{}, ""
	ctxKept.Unlock()

	dir := gateway.HistoryDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	day := now.Format("2006-01-02")
	var b bytes.Buffer
	for i, agent := range []string{"test-client/1.0", "test-agent", "pi", "kimi-code-cli", "Python-urllib"} {
		r := ctxRoute(int64(i+1), agent, "s", 30000, 1000, 200000, 0)
		r.Time = now.Add(-time.Duration(5-i) * time.Minute)
		j, _ := json.Marshal(r)
		b.Write(append(j, '\n'))
	}
	if err := os.WriteFile(filepath.Join(dir, day+".jsonl"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	var hist struct {
		Routes []gateway.Route `json:"routes"`
	}
	getJSON(t, mux, "/api/gateway/history?day="+day, &hist)
	var got []string
	for _, r := range hist.Routes {
		got = append(got, r.Agent)
	}
	want := []string{"test-agent", "test-agent", "pi", "kimi-code-cli", "Python-urllib"}
	if len(got) != len(want) {
		t.Fatalf("history's agents %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("history's agents %v, want %v", got, want)
		}
	}

	var ctx ctxJSON
	getJSON(t, mux, "/api/context?days=1", &ctx)
	cards := map[string]int{}
	for _, a := range ctx.Agents {
		cards[a.Agent] = a.Calls
	}
	if cards["test-client"] != 0 || cards["test-agent"] != 2 || cards["pi"] != 1 || cards["kimi-code-cli"] != 1 {
		t.Fatalf("the Context tab's agent cards: %v, want the plugin's two calls together and Pi and the unknown client separate", cards)
	}
	for _, s := range ctx.Sessions {
		if s.Agent == "test-client" {
			t.Fatalf("a session under the raw plugin name: %+v", s)
		}
	}
}
