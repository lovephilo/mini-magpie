package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

type ownSearchTestUpstream struct {
	asks atomic.Int32
}

func newOwnSearchTestProvider(t *testing.T) (provider.Provider, *ownSearchTestUpstream) {
	t.Helper()
	u := &ownSearchTestUpstream{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.asks.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, aiStudioGrounded)
	}))
	t.Cleanup(s.Close)
	hosts := searchHosts[provider.Gemini]
	searchHosts[provider.Gemini] = append(slices.Clone(hosts), provider.HostOf(s.URL))
	t.Cleanup(func() { searchHosts[provider.Gemini] = hosts })
	p := provider.Provider{ID: "searcher", Name: "Search provider", Key: "test-key", Gemini: s.URL + "/v1beta", Models: []string{"gemini-2.5-flash"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	return p, u
}
