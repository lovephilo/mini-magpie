//go:build darwin || linux

package gui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// Web.Wait drains the gateway on quit and before replacing the process on
// restart. A session named by Pi remains readable across both paths.
func TestWebShutdownKeepsGatewaySession(t *testing.T) {
	if n := len(os.Args); n >= 3 && os.Args[n-3] == "web-shutdown-child" {
		webShutdownChild(t, os.Args[n-2], os.Args[n-1])
		return
	}
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"fixture-response","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	defer vendor.Close()
	for _, mode := range []string{"quit", "restart"} {
		t.Run(mode, func(t *testing.T) {
			testenv.SetHome(t, t.TempDir())
			t.Setenv("MAGPIE_ADDR", "127.0.0.1:0")
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Chat: vendor.URL + "/v1", Models: []string{"m1"}}); err != nil {
				t.Fatal(err)
			}
			if err := settings.SetGatewayConversations(true); err != nil {
				t.Fatal(err)
			}
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, self, "-test.run=^TestWebShutdownKeepsGatewaySession$", "-test.v", "--", "web-shutdown-child", mode, "before")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", mode, err, out)
			}
		})
	}
}

func webShutdownChild(t *testing.T, mode, phase string) {
	t.Helper()
	const session = "fixture-pi-session"
	gw := serveGateway()
	if gw == nil {
		t.Fatal("test gateway did not start")
	}
	t.Cleanup(stopServing)
	eventually(t, "test gateway did not listen", func() bool { return gw.Addr() != "" })
	turn := "first-turn"
	if phase == "after" {
		turn = "next-turn"
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+gw.Addr()+"/v1/chat/completions", strings.NewReader(`{"model":"relay/m1","messages":[{"role":"user","content":"`+turn+`"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pi (coding-agent)")
	req.Header.Set("x-session-affinity", session)
	c := &http.Client{Timeout: 10 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !strings.Contains(string(body), `"ok"`) || res.Header.Get("X-Magpie-Session") != session {
		t.Fatalf("Pi turn: %d %s, session %q, %v", res.StatusCode, body, res.Header.Get("X-Magpie-Session"), err)
	}
	if phase == "after" {
		rw := httptest.NewRecorder()
		Handler(nil, gw).ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/api/sessions/transcript?agent=pi&id="+session, nil))
		var transcript sessions.Transcript
		if err := json.Unmarshal(rw.Body.Bytes(), &transcript); err != nil || rw.Code != http.StatusOK ||
			!strings.Contains(rw.Body.String(), "first-turn") || !strings.Contains(rw.Body.String(), "next-turn") {
			t.Fatalf("Pi session after %s: %d %s %v", mode, rw.Code, rw.Body, err)
		}
		return
	}
	w := &Web{srv: &http.Server{}, quit: make(chan struct{}), key: "0123456789abcdef0123456789abcdef"}
	close(w.quit)
	webReexec.Store(mode == "restart")
	os.Args[len(os.Args)-1] = "after"
	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if mode == "restart" {
		t.Fatal("the Unix restart returned without replacing the process")
	}
	backendCtx, endBackend = context.WithCancel(context.Background())
	served.Store(nil)
	webShutdownChild(t, mode, "after")
}
