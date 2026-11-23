package gui

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/stats"
)

// Discover's counts, from the read-only stats endpoint: each plugin's users
// and likes, and each MCP server's users for the Library's market, asked at
// most every hour.

var (
	countsMu  sync.Mutex
	countsAt  time.Time
	countsGot *stats.Board
)

// pluginCountsAsk is stats.PluginCounts, overridable in tests.
var pluginCountsAsk = stats.PluginCounts

// pluginCounts returns the cached counts, refreshing at most once per hour;
// a failed fetch retains previously cached values and retries after a minute.
func pluginCounts(ctx context.Context) (stats.Board, error) {
	countsMu.Lock()
	defer countsMu.Unlock()
	if countsGot != nil && time.Since(countsAt) < time.Hour {
		return *countsGot, nil
	}
	got, err := pluginCountsAsk(ctx)
	if err != nil {
		countsAt = time.Now().Add(-time.Hour + time.Minute)
		if countsGot != nil {
			return *countsGot, err
		}
		return stats.Board{}, err
	}
	countsGot, countsAt = &got, time.Now()
	return got, nil
}

func pluginCountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/plugins/counts", func(rw http.ResponseWriter, r *http.Request) {
		got, err := pluginCounts(r.Context())
		if got.Plugins == nil {
			got.Plugins = map[string]stats.Counts{}
		}
		if got.Servers == nil {
			got.Servers = map[string]stats.Counts{}
		}
		out := map[string]any{"plugins": got.Plugins, "servers": got.Servers, "liked": []string{}}
		if err != nil {
			out["error"] = err.Error()
		}
		writeJSON(rw, out)
	})
}
