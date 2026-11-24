package gateway

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/budget"
	"github.com/lovephilo/mini-magpie/internal/gwtool"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// When no provider can search, magpie's web_search tool is answered by a
// search API the user gave a key to (#419): what it found goes to the
// model as it came, each page's title, address and what it says, with no
// model asked to read it first.

// searchHits is how many pages a search API is asked for when the search
// names no count and the user set none (settings.SearchCount), and
// searchHitsMost the most one may name (web_search's count): Brave and
// Tavily take no more than 20.
const (
	searchHits     = settings.SearchCountDefault
	searchHitsMost = settings.SearchCountMost
)

type searchCountKey struct{}

// withSearchCount is ctx with the search in it asking for n pages, held
// to 1 through searchHitsMost.
func withSearchCount(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, searchCountKey{}, min(max(n, 1), searchHitsMost))
}

// searchCount is how many pages the search in ctx asks for: the count it
// named (withSearchCount), else the count the user set in Settings › Web
// search (#5545), searchHits when they set none.
func searchCount(ctx context.Context) int {
	if n, ok := ctx.Value(searchCountKey{}).(int); ok {
		return n
	}
	return settings.Shared().SearchPages()
}

// pageText is the most of a page's text a hit carries.
const pageText = 1500

// foundPage is one page a search API found.
type foundPage = gwtool.SearchPage

// canSearch is whether magpie can answer its web_search tool: plugins/search
// is on (searchServed), and a provider searches for it, or a search API
// does.
func canSearch() bool {
	if !searchServed() {
		return false
	}
	if _, _, ok := searcher(); ok {
		return true
	}
	return len(provider.SearchAPIs()) > 0
}

// CanSearch is canSearch for the agents' rows: whether a web_search
// server tool asked of any model here is answered.
func CanSearch() bool { return canSearch() }

// Searcher names the provider and model magpie searches with for a model
// that can't, "" when none can.
func Searcher() string {
	if p, m, ok := searcher(); ok {
		return searcherName(p, m)
	}
	return ""
}

// searcherName is a searcher by its provider and model; a Kimi Code plan,
// which searches with no model, and a ChatGPT account by the backend's
// search, by its name.
func searcherName(p provider.Provider, model string) string {
	if model == "" || model == codexSearchModel {
		return p.Name
	}
	if e, ok := provider.ServedEntryOf(p.ID + "/" + model); ok && e.Name != "" {
		model = e.Name
	}
	return p.Name + " · " + model
}

// AutoSearcher names the provider and model magpie picks to search with
// when Settings names none, "" when none can.
func AutoSearcher() string {
	if p, m, ok := autoSearcher(); ok {
		return searcherName(p, m)
	}
	return ""
}

// NamedSearchModel is the model the searcher Settings names searches with,
// as "<provider>/<model>": what an agent's own web search row asks, so a
// search goes to the searcher the user picked rather than first to the
// agent's model (dsh, 我只会玩单机 on Discord). "" when Settings names
// none, provider search is off, the one named can't be used, or it
// searches with no model (a Kimi Code plan's search service).
func NamedSearchModel() string {
	p, m, why := chosenSearcher()
	if p == nil || why != "" || m == "" || m == codexSearchModel {
		return ""
	}
	return p.ID + "/" + m
}

// SearcherUnused is why the searcher Settings names isn't used (one of
// the Searcher* reasons), "" when it is or none is named.
func SearcherUnused() string {
	_, _, why := chosenSearcher()
	return why
}

// apiSearch asks the search APIs, in their order, until one answers. Two
// or more marked mix (SearchAPI.Mix, #2845) are asked first, together,
// and what they found is merged (askSearchAPIsTogether); the others are
// asked, in order, only when none of those found anything.
func (s *Server) apiSearch(ctx context.Context, query string) (string, []Hit, error) {
	query, err := maskedQuery(ctx, query, nil)
	if err != nil {
		return "", nil, err
	}
	var errs []error
	apis := provider.SearchAPIs()
	if mixed := slices.DeleteFunc(slices.Clone(apis), func(a provider.SearchAPI) bool { return !a.Mix }); len(mixed) > 1 {
		pages, err := s.askSearchAPIsTogether(ctx, mixed, query)
		if len(pages) > 0 {
			said, hits := pagesSaid(pages)
			return said, hits, nil
		}
		errs = append(errs, err)
		apis = slices.DeleteFunc(apis, func(a provider.SearchAPI) bool { return a.Mix })
	}
	for _, a := range apis {
		pages, err := s.askSearchAPIKeys(ctx, a, query)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.Name(), err))
			continue
		}
		if len(pages) == 0 {
			errs = append(errs, fmt.Errorf("%s found nothing", a.Name()))
			continue
		}
		said, hits := pagesSaid(pages)
		return said, hits, nil
	}
	return "", nil, errors.Join(errs...)
}

// searchMixMost is the most pages a mixed search gives the model: two
// search APIs' worth of the count the search asks for (searchCount: the
// one it named, else the user's, 6 by default), never more than one
// search may name (searchHitsMost).
func searchMixMost(ctx context.Context) int {
	return min(2*searchCount(ctx), searchHitsMost)
}

// askSearchAPIsTogether asks each search API at once, each with its own
// keys and timeouts as when it is asked alone (askSearchAPIKeys), and
// merges what they found (mixedPages). One that fails or finds nothing
// leaves the others' pages; the error says what each of those said.
func (s *Server) askSearchAPIsTogether(ctx context.Context, apis []provider.SearchAPI, query string) ([]foundPage, error) {
	found := make([][]foundPage, len(apis))
	errs := make([]error, len(apis))
	var wg sync.WaitGroup
	for i, a := range apis {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pages, err := s.askSearchAPIKeys(ctx, a, query)
			switch {
			case err != nil:
				errs[i] = fmt.Errorf("%s: %w", a.Name(), err)
			case len(pages) == 0:
				errs[i] = fmt.Errorf("%s found nothing", a.Name())
			}
			found[i] = pages
		}()
	}
	wg.Wait()
	return mixedPages(found, searchMixMost(ctx)), errors.Join(errs...)
}

// mixedPages takes the search APIs' pages in turn, in the APIs' order:
// each one's first, then each one's second. A page an earlier one gave is
// left out (by pageKey), and there are at most most of them.
func mixedPages(found [][]foundPage, most int) []foundPage {
	var out []foundPage
	seen := map[string]bool{}
	for rank := 0; len(out) < most; rank++ {
		more := false
		for _, pages := range found {
			if rank >= len(pages) {
				continue
			}
			more = true
			if k := pageKey(pages[rank].URL); !seen[k] && len(out) < most {
				seen[k] = true
				out = append(out, pages[rank])
			}
		}
		if !more {
			break
		}
	}
	return out
}

// pageKey is a page's address as two search APIs may write it apart: host
// in lower case, http and https alike, without its fragment or a closing
// slash.
func pageKey(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	u.Scheme, u.Host, u.Fragment, u.RawFragment = "https", strings.ToLower(u.Host), "", ""
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/"), ""
	return u.String()
}

// askSearchAPIKeys asks a search API with its keys, in searchKeyOrder:
// on to the next while one is refused (out of credit, rate limited,
// turned away; #1477), which then rests (searchRestFor). Anything else, such as
// no answer in time, isn't about the key, and the next isn't tried.
func (s *Server) askSearchAPIKeys(ctx context.Context, a provider.SearchAPI, query string) ([]foundPage, error) {
	if v, ok := provider.SearchVendorOf(a.Vendor); ok && v.Plugin != "" && v.Auth != "" {
		return s.askSearchSignedIn(ctx, a, v, query)
	}
	keys := a.Keys()
	if len(keys) == 0 {
		keys = []string{""}
	}
	var errs []error
	for _, i := range searchKeyOrder(a, keys, time.Now()) {
		one := a
		one.Key = keys[i]
		ctx, _ := withSearchWire(ctx, one.Key)
		ctx, cancel := context.WithTimeout(ctx, searchTimeout/4)
		start := time.Now()
		pages, err := s.askSearchAPI(ctx, one, query)
		cancel()
		s.logSearchAPI(ctx, one, query, start, len(pages), err)
		if err == nil {
			wakeSearchKey(a.Vendor, keys[i])
			return pages, nil
		}
		var r searchRefused
		refused := errors.As(err, &r)
		if refused && keys[i] != "" {
			d, why := searchRestFor(a.Vendor, r.Status, r.RetryAfter, time.Now())
			restSearchKey(a.Vendor, keys[i], d, why, time.Now())
		}
		if len(keys) > 1 {
			err = fmt.Errorf("%s: %w", keyLabel(i, keys[i]), err)
		}
		errs = append(errs, err)
		if !refused {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// logSearchAPI writes the request log's row of one ask of a search API
// with one key (usage.SourceSearch; cybercaius on Discord: which search
// API each search used, and how much, couldn't be seen): the API by name,
// where it was asked, the key masked, how long it took and how it ended.
func (s *Server) logSearchAPI(ctx context.Context, a provider.SearchAPI, query string, start time.Time, found int, err error) {
	rec := usage.Record{Requested: a.Name(), Host: provider.HostOf(a.Base())}
	if a.Key != "" {
		rec.ProviderKeyID, rec.ProviderKeyName = searchKeyID(a.Vendor, a.Key), provider.MaskSearchKey(a.Key)
	}
	s.logSearch(ctx, rec, query, start, found, err)
}

// logSearch writes rec, a search magpie ran with a search API or a plan's
// own search service, as the request log's row of it: the agent it was
// for, how long it took and how it ended (200, the API's refusal, the
// error, "found nothing"). The query is never kept, nor said in the
// error: the row may go to another computer the usage syncs with. The
// ask is a request of the Routing page's and Recent calls', its exchange
// kept by the request archive when it is on (keepSearch).
func (s *Server) logSearch(ctx context.Context, rec usage.Record, query string, start time.Time, found int, err error) {
	rec.Time, rec.Agent, rec.Kind, rec.Source = start, "magpie", "web_search", usage.SourceSearch
	rec.Millis = time.Since(start).Milliseconds()
	if f := searchFor(ctx); f != nil && f.Agent != "" {
		rec.Agent = f.Agent
	}
	who := access.Caller(ctx)
	rec.CallerKeyID, rec.CallerKeyName, rec.CallerIssuerID = who.KeyID, who.KeyName, who.IssuerID()
	switch {
	case err != nil && found == 0 && errors.Is(err, errFoundNothing):
		rec.Error = "found nothing"
	case err != nil:
		said := err.Error()
		var ue *url.Error // its URL holds the query of an API asked by GET
		if errors.As(err, &ue) {
			said = ue.Op + " " + provider.HostOf(ue.URL) + ": " + ue.Err.Error()
		}
		if q := strings.TrimSpace(query); q != "" {
			for _, form := range []string{q, url.QueryEscape(q), url.PathEscape(q)} {
				said = strings.ReplaceAll(said, form, "…")
			}
		}
		rec.Error = keepMsg(said)
		var r searchRefused
		if errors.As(err, &r) {
			rec.Status = r.Status
		}
	case found == 0:
		rec.Error = "found nothing"
	default:
		rec.Status = http.StatusOK
	}
	s.keepSearch(ctx, &rec, start)
	budget.Append(rec)
}

// searchRefused is a search API's refusal of the key it was asked with,
// by its status: 401/403 turned away, 402/432/433 out of credit (Tavily's
// plan and pay-as-you-go limits), 429 rate limited.
type searchRefused = gwtool.SearchRefusedError

// keyRefusal is whether an answer's status is about the key it was asked
// with (searchRefused).
func keyRefusal(status int) bool {
	switch status {
	case 401, 402, 403, 429, 432, 433:
		return true
	}
	return false
}

// pagesSaid is what the pages a search found say, as its model is given
// it, and the pages as the client hears of them.
func pagesSaid(pages []foundPage) (string, []Hit) {
	var b strings.Builder
	var hits []Hit
	for i, p := range pages {
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, p.Title, p.URL)
		if p.Text != "" {
			b.WriteString(p.Text + "\n")
		}
		b.WriteString("\n")
		hits = append(hits, Hit{Title: p.Title, URL: p.URL, PageAge: p.Age, Cited: p.Text})
	}
	return strings.TrimSpace(b.String()), hits
}

// askSearchAPI asks one search API for the query. Built-in external search
// APIs are executed by plugins/search via the gwtool.SearchAPI port.
func (s *Server) askSearchAPI(ctx context.Context, a provider.SearchAPI, query string) ([]foundPage, error) {
	if v, ok := provider.SearchVendorOf(a.Vendor); ok && v.Plugin != "" {
		return s.askPluginSearch(ctx, a, v, query)
	}
	ask, ok := gwtool.SearchAPI()
	if !ok {
		return nil, gwtool.ErrSearchAPIOff
	}
	return ask(ctx, gwtool.SearchAPIRequest{
		API:       a,
		Query:     query,
		Count:     searchCount(ctx),
		PageText:  pageText,
		UserAgent: SearchAgent,
		Client:    s.client,
		Tap:       tapSearch,
	})
}

// runPluginSearch asks a plugin's search API in the host (a test's has no host).
var runPluginSearch = plugin.RunSearch

// askPluginSearch asks a search API a plugin gives (its search hook) in the
// plugin host. It is asked as a built-in is: from askSearchAPIKeys, so with
// the user's keys in their order, the same time to answer, the same rest of
// a key it refused (the plugin throws an error with a status) and the same
// row in the request log; and with the query apiSearch masked. What it
// found is cut and cleaned as a built-in's pages are.
func (s *Server) askPluginSearch(ctx context.Context, a provider.SearchAPI, v provider.SearchVendor, query string) ([]foundPage, error) {
	n := searchCount(ctx)
	got, err := runPluginSearch(ctx, v.Plugin, v.PluginID, query, n, a.Key, a.Base())
	notePluginSearch(ctx, v.Plugin, pluginSearchAsked(v, query, n, a.Base(), a.Key, ""), got, err)
	if err != nil {
		var r plugin.SearchRefused
		if errors.As(err, &r) {
			msg := r.Msg
			if a.Key != "" {
				msg = strings.ReplaceAll(msg, a.Key, provider.MaskSearchKey(a.Key))
			}
			if keyRefusal(r.Status) {
				return nil, searchRefused{Status: r.Status, Msg: msg, RetryAfter: r.RetryAfter}
			}
			return nil, errors.New(msg)
		}
		if ctx.Err() != nil {
			return nil, errors.New("no answer in time")
		}
		if a.Key != "" {
			err = errors.New(strings.ReplaceAll(err.Error(), a.Key, provider.MaskSearchKey(a.Key)))
		}
		return nil, err
	}
	return pluginPages(got, n), nil
}

// pluginPages are the pages a plugin's search found, cut and cleaned as a
// built-in's are, at most n.
func pluginPages(got []plugin.SearchPage, n int) []foundPage {
	var pages []foundPage
	for _, r := range got {
		if r.URL == "" {
			continue
		}
		title := searchPlain(r.Title)
		if title == "" {
			title = r.URL
		}
		pages = append(pages, foundPage{Title: title, URL: r.URL, Text: clipText(searchPlain(r.Text), pageText), Age: r.Age})
		if len(pages) == n {
			break
		}
	}
	return pages
}

var searchTags = lazyre.New(`<[^>]*>`)

// searchPlain is a search API's text without the tags it marks matches with
// (Brave's <strong>), on one line.
func searchPlain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(searchTags.ReplaceAllString(s, ""))), " ")
}

// clipText cuts s to at most n bytes, at a rune.
func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
