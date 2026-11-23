package gateway

import (
	"context"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// searchOnKey holds the provider serving the conversation a search is
// made for.
type searchOnKey struct{}

// canSearchFor is whether a model of p that can't search is given magpie's
// search, using its own provider or an available searcher.
func canSearchFor(p provider.Provider) bool {
	return searchesOwn(p) || canSearch()
}

// searchesOwn reports whether a provider can search for its own models
// with Gemini when provider search is enabled.
func searchesOwn(p provider.Provider) bool {
	if !searchServed() || settings.Shared().Searcher == "off" {
		return false
	}
	return geminiKeySearches(p) && searcherModel(p) != ""
}

// searchingOn is ctx for the searches made for a model of p.
func searchingOn(ctx context.Context, p provider.Provider) context.Context {
	return context.WithValue(ctx, searchOnKey{}, p)
}

// ownSearcher is the conversation's provider when its Gemini can search
// separately from the request's function tools.
func ownSearcher(ctx context.Context) (provider.Provider, bool) {
	p, ok := ctx.Value(searchOnKey{}).(provider.Provider)
	return p, ok && searchesOwn(p)
}

// ownSearch searches with the conversation's own provider (ownSearcher).
func (s *Server) ownSearch(ctx context.Context, p provider.Provider, query string) (string, []Hit, error) {
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, searchingKey{}, true), searchTimeout)
	defer cancel()
	return s.searchWith(ctx, p, searcherModel(p), query, "")
}

// searchBy uses the ChatGPT backend search or queries a model.
func (s *Server) searchBy(ctx context.Context, p provider.Provider, model, query, effort string) (string, []Hit, error) {
	if model == codexSearchModel && codexSearches(p) {
		return s.codexSearchBy(ctx, p, query)
	}
	return s.searchWith(ctx, p, model, query, effort)
}

// logOwnSearch records the outcome of a provider's search service.
func (s *Server) logOwnSearch(ctx context.Context, p provider.Provider, where, query string, start time.Time, found int, err error) {
	s.logSearch(ctx, usage.Record{Provider: p.ID, Requested: p.Name, Host: provider.HostOf(where)}, query, start, found, err)
}

// askOwnSearch calls the search service at where and
// logs it (logOwnSearch), its exchange kept as ask sends it (tapSearch).
func (s *Server) askOwnSearch(ctx context.Context, p provider.Provider, where, query string,
	ask func(context.Context, provider.Provider, string) (string, []Hit, error)) (string, []Hit, error) {
	ctx, _ = withSearchWire(ctx, p.Key)
	start := time.Now()
	said, hits, err := ask(ctx, p, query)
	s.logOwnSearch(ctx, p, where, query, start, len(hits), err)
	return said, hits, err
}
