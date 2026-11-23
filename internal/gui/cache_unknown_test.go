package gui

import (
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

func TestContextUnknownCacheIsNotAMiss(t *testing.T) {
	var routes []gateway.Route
	for i := range 6 {
		r := ctxRoute(int64(i+1), "pi", "s1", 8000, 1000*i, 1000000, 0)
		r.Usage = []gateway.RouteUsage{{Provider: "example-plugin", Input: 9000, CacheUnknown: true}}
		routes = append(routes, r)
	}
	out := contextOf(routes, 1)
	a := out.Agents[0]
	if a.Scores[0].Key != "cache" || a.Scores[0].Points != 18 || a.Cache != 0 {
		t.Fatalf("cache %v, score %+v", a.Cache, a.Scores[0])
	}
	if slices.Contains(tagKeys(a), "cache-misses") {
		t.Fatalf("tags %v", tagKeys(a))
	}
	for _, p := range out.Sessions[0].Points {
		if !p.CacheUnknown {
			t.Fatalf("point %+v", p)
		}
	}
}
