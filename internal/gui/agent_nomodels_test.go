package gui

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
)

// Pi and an installed plugin with a model picker report the same error
// when the gateway has no models to give them.
func TestAgentConnectNoModels(t *testing.T) {
	home := sandboxHome(t)
	testPiModel(t, home, "openai/gpt-5.5")
	testModelAgent(t, home)
	for _, row := range []struct{ id, name string }{{"pi", "Pi"}, {"fixture", "Fixture Agent"}} {
		rec := httptest.NewRecorder()
		Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/connect/"+row.id, strings.NewReader("{}")))
		var out map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 400 || out["code"] != "no_models" || out["agent"] != row.name || !strings.Contains(out["error"], "Add a provider or subscription") {
			t.Fatalf("%s: %d %s", row.id, rec.Code, rec.Body)
		}
	}
}

// znuaibot (#1989): magpie has models, none left in the agent's lists. The
// answer carries code all_hidden and the agent's name, which the GUI says
// in the reader's language, pointing at the agent's Model list.
func TestAgentConnectAllHidden(t *testing.T) {
	rec := httptest.NewRecorder()
	fail(rec, fmt.Errorf("connect: %w", &agent.AllHiddenError{Agent: "OpenCode"}))
	var out map[string]string
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 400 || out["code"] != "all_hidden" || out["agent"] != "OpenCode" || !strings.Contains(out["error"], "Model list › Pick") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
