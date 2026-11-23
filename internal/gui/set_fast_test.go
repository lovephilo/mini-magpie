package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The response to a Pi model pick includes the new state. Neither that
// response nor the next state read needs the upstream model list.
func TestSetAnswersWhileCustomProviderHangs(t *testing.T) {
	home := sandboxHome(t)
	release := make(chan struct{})
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer func() { close(release); vendor.Close() }()
	if err := provider.Save(provider.Provider{ID: "slow", Name: "Slow", Chat: vendor.URL + "/v1", Key: "k", Models: []string{"m1", "m2"}}); err != nil {
		t.Fatal(err)
	}
	cfg := testPiModel(t, home, "openai/gpt-5.5")
	srv := httptest.NewServer(Handler(nil, nil))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	client := &http.Client{Timeout: 10 * time.Second}
	call := func(method, path, body, want string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s waited on the provider: %v", method, path, err)
		}
		defer res.Body.Close()
		var state stateJSON
		if err := json.NewDecoder(res.Body).Decode(&state); err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: status %d, %v", method, path, res.StatusCode, err)
		}
		for _, a := range state.Agents {
			if a.ID == "pi" && len(a.Fields) > 0 && a.Fields[0].Value == want {
				return
			}
		}
		t.Fatalf("%s %s: Pi should show %q, got %+v", method, path, want, state.Agents)
	}
	for _, want := range []string{"magpie/slow/m1", "magpie/slow/m2"} {
		call(http.MethodPost, "/api/set", `{"agent":"pi","field":"model","value":"`+want+`"}`, want)
		call(http.MethodGet, "/api/state", "", want)
	}
	if m, _ := edit.GetJSON(cfg, "defaultModel"); m != "slow/m2" {
		t.Fatalf("Pi model: %q", m)
	}
}
