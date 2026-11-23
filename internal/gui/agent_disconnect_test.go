package gui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The Agents page's Disconnect: an agent magpie is in says so (wired), and
// disconnecting it puts back the model the user had and answers with the
// agent no longer wired.
func TestAgentDisconnectAPI(t *testing.T) {
	home := sandboxHome(t)
	testPiModel(t, home, "openai/gpt-5.4")
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	h := Handler(nil, nil)
	call := func(path, body string) stateJSON {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != 200 {
			t.Fatalf("%s %d %s", path, rec.Code, rec.Body)
		}
		var s stateJSON
		json.Unmarshal(rec.Body.Bytes(), &s)
		return s
	}
	pi := func(s stateJSON) agentJSON {
		for _, a := range s.Agents {
			if a.ID == "pi" {
				return a
			}
		}
		t.Fatalf("no pi in %+v", s.Agents)
		return agentJSON{}
	}
	if pi(call("/api/state", "")).Wired {
		t.Fatal("wired before magpie set anything")
	}
	if !pi(call("/api/set", `{"agent":"pi","field":"model","value":"magpie/relay/m1"}`)).Wired {
		t.Fatal("not wired on a magpie model")
	}
	a := pi(call("/api/agents/disconnect/pi", "{}"))
	if a.Wired || a.Fields[0].Value != "openai/gpt-5.4" {
		t.Fatalf("after disconnect: wired %v, model %q", a.Wired, a.Fields[0].Value)
	}
}
