package gui

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A saved decision provider can keep or change its endpoint and be copied.
// Its preset metadata describes the existing editor only.
func TestProviderSaveDecideEndpoint(t *testing.T) {
	sandboxHome(t)
	const id = "cloudflare-jev"
	legacy, err := provider.FromPreset(id)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Key, legacy.Decide = "fixture-key", "http://127.0.0.1:1/client/v4/accounts/previous/ai/run"
	if err := provider.Save(legacy); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	post := func(body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/provider/save", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("save: %d %s, want %d", w.Code, w.Body, want)
		}
	}
	check := func(id, endpoint string) {
		t.Helper()
		p, err := provider.Find(id)
		if err != nil || p.Preset != legacy.Preset || p.Key != legacy.Key || p.Decide != endpoint {
			t.Fatalf("%s: %+v %v", id, p, err)
		}
	}
	var got providersJSON
	getJSON(t, mux, "/api/providers", &got)
	isLegacy := func(p presetJSON) bool { return p.ID == id }
	if slices.ContainsFunc(got.Presets, isLegacy) || !slices.ContainsFunc(got.SavedPresets, isLegacy) {
		t.Fatalf("legacy preset exposed for adding or missing from saved metadata: %+v %+v", got.Presets, got.SavedPresets)
	}
	post(`{"id":"cloudflare-jev","preset":"cloudflare-jev"}`, http.StatusOK)
	check(id, legacy.Decide)
	const endpoint = "http://127.0.0.1:1/client/v4/accounts/updated/ai/run"
	post(`{"id":"cloudflare-jev","preset":"cloudflare-jev","decide":"`+endpoint+`/ "}`, http.StatusOK)
	check(id, endpoint)
	post(`{"id":"new-jev","preset":"cloudflare-jev","new":true,"key":"another"}`, http.StatusBadRequest)
	post(`{"id":"new-jev","preset":"cloudflare-jev","new":true,"from":"cloudflare-jev","key":"another"}`, http.StatusBadRequest)
	if _, err := provider.Find("new-jev"); err == nil {
		t.Fatal("a refused add wrote to the provider list")
	}
	post(`{"id":"new-jev","name":"Workspace copy","preset":"cloudflare-jev","new":true,"copyOf":"cloudflare-jev"}`, http.StatusOK)
	check("new-jev", endpoint)
	check(id, endpoint)
}
