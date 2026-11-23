package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/memdistill"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
	"github.com/tidwall/gjson"
)

// Learning launched from the Memory API sends only a newly joined source
// through the real gateway, even if that source's latest request is older.
func TestMemoryGatewayLearningAfterClientRemapping(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	prompts := make(chan string, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		prompts <- gjson.GetBytes(body, "messages.0.content").String()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"reply","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"[]"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":1}}`)
	}))
	t.Cleanup(upstream.Close)
	if err := provider.Save(provider.Provider{ID: "learning-fixture", Name: "Learning fixture", Anthropic: upstream.URL, Key: "k", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	gw := gateway.New()
	previous := served.Swap(gw)
	t.Cleanup(func() { served.Store(previous) })
	t.Cleanup(memdistill.Stop)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{"learning-first": "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	const id = "learning-api-session"
	at := time.Now().Add(-time.Hour)
	add := func(agent string, when time.Time, label string, history ...string) {
		t.Helper()
		var input []sessions.Part
		for _, text := range history {
			input = append(input, sessions.Part{Role: "user", Kind: "text", Text: text})
		}
		input = append(input, sessions.Part{Role: "user", Kind: "text", Text: label + " first"}, sessions.Part{Role: "user", Kind: "text", Text: label + " second"})
		turn := sessions.GatewayTurn{Agent: agent, Session: id, Time: when, Status: http.StatusOK,
			Input: input, Output: []sessions.Part{{Role: "assistant", Kind: "text", Text: "done"}}}
		if err := sessions.SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
		usage.Append(usage.Record{Time: when, Agent: agent, Session: id, Provider: "fixture", Model: "m", Input: 1, Status: http.StatusOK})
	}
	add("learning-first", at, "first-source")
	mux := http.NewServeMux()
	memoryDistillRoutes(mux)
	run := func(path, body string, after time.Time) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("start learning: %d %s", w.Code, w.Body)
		}
		var prompt string
		select {
		case prompt = <-prompts:
		case <-time.After(5 * time.Second):
			t.Fatal("learning did not reach the upstream model")
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			st, err := memdistill.Load()
			if err != nil {
				t.Fatal(err)
			}
			if !memdistill.Running() && st.Last.After(after) {
				return prompt
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("learning did not finish")
		return ""
	}
	first := run("/api/memory/distill", `{"on":true,"model":"learning-fixture/m"}`, time.Time{})
	if !strings.Contains(first, "first-source first") {
		t.Fatalf("first model request: %q", first)
	}
	state, err := memdistill.Load()
	if err != nil {
		t.Fatal(err)
	}
	add("learning-older", at.Add(-time.Hour), "older-source", "first-source first", "first-source second")
	cfg = settings.Load()
	cfg.ClientAgents = map[string]string{"learning-first": "pi", "learning-older": "pi"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	second := run("/api/memory/distill/run", `{}`, state.Last)
	if !strings.Contains(second, "older-source first") || strings.Contains(second, "first-source") {
		t.Fatalf("second model request: %q", second)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/memory/distill", nil))
	var view map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || w.Code != http.StatusOK || view["read"] != float64(1) || view["gatewaySources"] != nil || view["gatewayGroups"] != nil {
		t.Fatalf("learning view: %d %s, %v", w.Code, w.Body, err)
	}
}
