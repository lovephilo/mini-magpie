package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestCodexAgentsV1GatewaySetting(t *testing.T) {
	home := sandboxHome(t)
	const original = "model = \"gpt-5.5\"\n\n[features]\nmulti_agent_v2 = true\n"
	cfg := filepath.Join(home, ".codex", "config.toml")
	writeAgentTestFile(t, cfg, original)
	h := Handler(nil, nil)
	for _, tc := range []struct {
		body string
		want bool
	}{{`{"on":true}`, true}, {`{"on":false}`, false}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/settings/codex-agents-v1", strings.NewReader(tc.body)))
		var out struct{ CodexAgentsV1 bool }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil || out.CodexAgentsV1 != tc.want || settings.Load().CodexAgentsV1 != tc.want {
			t.Fatalf("%s: %d %s %v", tc.body, rec.Code, rec.Body, err)
		}
		if got, err := os.ReadFile(cfg); err != nil || string(got) != original {
			t.Fatalf("gateway setting rewrote the old Codex config: %s %v", got, err)
		}
	}
}
