package gui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/stats"
)

// Discover's counts, and the Library market's servers', are asked once an hour;
// a failed ask keeps what was held; POST /api/plugins/like is not exposed.
func TestPluginCountsReadOnly(t *testing.T) {
	h := builtinHome(t)
	asked := 0
	wasAsk := pluginCountsAsk
	t.Cleanup(func() {
		pluginCountsAsk = wasAsk
		countsGot, countsAt = nil, countsAt.AddDate(-1, 0, 0)
	})
	countsGot = nil
	fail := false
	pluginCountsAsk = func(context.Context) (stats.Board, error) {
		asked++
		if fail {
			return stats.Board{}, errors.New("offline")
		}
		return stats.Board{
			Plugins: map[string]stats.Counts{"opencode-a": {Users: 12, Likes: 3}},
			Servers: map[string]stats.Counts{"context7": {Users: 40}},
		}, nil
	}

	get := func() (out struct {
		Plugins map[string]stats.Counts `json:"plugins"`
		Servers map[string]stats.Counts `json:"servers"`
		Liked   []string                `json:"liked"`
		Error   string                  `json:"error"`
	}) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/plugins/counts", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("counts: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return
	}

	if c := get(); c.Plugins["opencode-a"] != (stats.Counts{Users: 12, Likes: 3}) || c.Servers["context7"].Users != 40 || len(c.Liked) != 0 {
		t.Fatalf("first: %+v", c)
	}
	get()
	if asked != 1 {
		t.Fatalf("asked %d times within the hour", asked)
	}

	// Write-side upstream like route must not be registered.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/plugins/like", strings.NewReader(`{"name":"opencode-a","on":true}`)))
	if rec.Code == http.StatusOK {
		t.Fatalf("expected POST /api/plugins/like to be unavailable, got 200: %s", rec.Body)
	}

	// An hour later, a failed ask keeps what was held.
	countsAt = countsAt.Add(-2 * 60 * 60 * 1e9)
	fail = true
	if c := get(); c.Plugins["opencode-a"].Users != 12 || c.Servers["context7"].Users != 40 || c.Error == "" {
		t.Fatalf("a failed ask: %+v", c)
	}
}
