package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A verify refusal of the remote's own account is the model's too, as its
// quota, credit and rate refusals are; the key's own limit there still
// rests the whole remote (#2077).
func TestRemoteMagpieVerifyAndKeyLimitScoping(t *testing.T) {
	c := candidate{p: provider.Provider{ID: "office", Preset: provider.RemoteMagpiePreset, Key: "k"}, model: "gemini/gemini-3-flash", rest: "office"}
	if !remoteModelRest(c, failRestricted, http.Header{}) || !remoteModelRest(c, failVerify, http.Header{}) {
		t.Error("a restricted or verify refusal from the other magpie rests the whole remote, not the model")
	}
	h := http.Header{}
	h.Set(remoteKeyLimitHeader, "2026-10-15T00:00:00Z")
	if remoteModelRest(c, failRestricted, h) || remoteModelRest(c, failVerify, h) || remoteModelRest(c, failQuota, h) {
		t.Error("the key's own limit there rests only the model, not the key")
	}
	if remoteModelRest(candidate{p: provider.Provider{ID: "office", Key: "k"}, model: "m", rest: "office"}, failRestricted, http.Header{}) {
		t.Error("a provider that isn't a remote magpie rests the model on a restricted refusal")
	}
}

// A verify refusal from the remote, now resting only its model, is still
// given again without asking while it is held (#152): the agent's
// reconnects aren't sent on to the remote that just refused, and the
// remote's other models are still asked.
func TestRemoteMagpieVerifyHeldOnTheModel(t *testing.T) {
	fresh(t)
	var asked []string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		asked = append(asked, req.Model)
		w.Header().Set("Content-Type", "application/json")
		if req.Model == "antigravity/gemini-3-pro" {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, verifyLinked)
			return
		}
		io.WriteString(w, `{"id":"x","choices":[{"index":0,"message":{"role":"assistant","content":"from `+req.Model+`"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(remote.Close)
	if err := provider.Save(provider.Provider{ID: "office", Name: "Office", Preset: provider.RemoteMagpiePreset, Key: "k",
		Chat: remote.URL + "/v1", Models: []string{"antigravity/gemini-3-pro", "kimi/kimi-k3"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	req := `{"model":"office/antigravity/gemini-3-pro","messages":[{"role":"user","content":"hi"}]}`
	code, body := postAs(t, s, "", req)
	msg := provider.APIError([]byte(body), "")
	if code != 403 || !strings.Contains(msg, "Verify your account to continue.") {
		t.Fatalf("%d %s", code, body)
	}
	for range 2 {
		if code, again := postAs(t, s, "", req); code != 403 || !sameVerify(provider.APIError([]byte(again), ""), msg) {
			t.Fatalf("held: %d %s", code, again)
		}
	}
	if code, body := postAs(t, s, "", `{"model":"office/kimi/kimi-k3","messages":[{"role":"user","content":"hi"}]}`); code != 200 || !strings.Contains(body, "from kimi/kimi-k3") {
		t.Fatalf("the remote's other model: %d %s", code, body)
	}
	if len(asked) != 2 || asked[0] != "antigravity/gemini-3-pro" || asked[1] != "kimi/kimi-k3" {
		t.Errorf("the remote was asked %v, want the verify once and kimi once", asked)
	}
}
