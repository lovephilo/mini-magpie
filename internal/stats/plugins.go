// Package stats reads read-only community plugin and MCP market popularity
// counts for Discover and the Library market. mini-magpie never reports usage
// telemetry or writes likes back to upstream services.
package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultSite is the read-only host serving community plugin and MCP market
// popularity counts.
const DefaultSite = "https://usemagpie.ai"

// Site returns the base URL for read-only plugin popularity counts;
// MAGPIE_SITE_HOST overrides it for testing.
func Site() string {
	if h := os.Getenv("MAGPIE_SITE_HOST"); h != "" {
		return strings.TrimRight(h, "/")
	}
	return DefaultSite
}

// Counts holds read-only weekly user and like counts for a plugin or server.
type Counts struct {
	Users int `json:"users,omitempty"`
	Likes int `json:"likes,omitempty"`
}

// Board holds read-only counts keyed by Discover plugin package and Library
// MCP market server id.
type Board struct {
	Plugins map[string]Counts `json:"plugins"`
	Servers map[string]Counts `json:"servers"`
}

// PluginCounts fetches read-only popularity counts for Discover plugins and
// Library MCP market servers.
func PluginCounts(ctx context.Context) (Board, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", Site()+"/api/plugins/stats", nil)
	if err != nil {
		return Board{}, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Board{}, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return Board{}, fmt.Errorf("plugin counts: %s", res.Status)
	}
	var out Board
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(&out); err != nil {
		return Board{}, err
	}
	if out.Plugins == nil {
		out.Plugins = map[string]Counts{}
	}
	if out.Servers == nil {
		out.Servers = map[string]Counts{}
	}
	return out, nil
}
