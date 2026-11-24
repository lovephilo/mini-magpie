package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/gwtool"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

const defaultPageText = 1500

// AskSearchAPI executes one built-in external search API request (Tavily,
// Brave, Exa, Firecrawl, Tencent Yuanbao WSA, TinyFish, SearXNG, or
// You.com) with same-origin redirect key protection and normalized pages.
func AskSearchAPI(ctx context.Context, req gwtool.SearchAPIRequest) ([]gwtool.SearchPage, error) {
	a := req.API
	n := req.Count
	if n <= 0 {
		n = 6
	}
	pageText := req.PageText
	if pageText <= 0 {
		pageText = defaultPageText
	}
	var r *http.Request
	var err error
	var sent []byte
	post := func(path string, body any) {
		b, _ := json.Marshal(body)
		sent = b
		if r, err = http.NewRequestWithContext(ctx, http.MethodPost, a.Base()+path, bytes.NewReader(b)); err == nil {
			r.Header.Set("Content-Type", "application/json")
		}
	}
	getAt := func(at string, q url.Values) {
		r, err = http.NewRequestWithContext(ctx, http.MethodGet, at+"?"+q.Encode(), nil)
	}
	get := func(path string, q url.Values) { getAt(a.Base()+path, q) }
	switch a.Vendor {
	case "tavily":
		post("/search", map[string]any{"query": req.Query, "max_results": n, "search_depth": "basic"})
	case "brave":
		get("/res/v1/web/search", url.Values{"q": {req.Query}, "count": {fmt.Sprint(n)}})
	case "exa":
		post("/search", map[string]any{"query": req.Query, "numResults": n,
			"contents": map[string]any{"text": map[string]any{"maxCharacters": pageText}}})
	case "firecrawl":
		post("/v2/search", map[string]any{"query": req.Query, "limit": n})
	case "wsa":
		// Tencent Cloud's Yuanbao Search by its service API key: Cnt is one
		// of 10/20/30/40/50, and a smaller one is turned away, so the fewest
		// that covers n, cut to n below.
		post("/SearchPro", map[string]any{"Query": req.Query, "Cnt": wsaCntFor(n)})
	case "tinyfish":
		// TinyFish's Search API: a GET at its root with the query; it takes
		// no count, answers a page of about 10, cut to n below.
		get("/", url.Values{"query": {req.Query}})
	case "searxng":
		get("/search", url.Values{"q": {req.Query}, "format": {"json"}})
	case "you":
		// With a key, its Search API; without one, its free search (#1626),
		// at an address of the user's own when one is set.
		switch {
		case a.Key != "":
			post("/v1/search", map[string]any{"query": req.Query, "count": n})
		case a.URL != "":
			get("/v1/agents/search", url.Values{"query": {req.Query}, "count": {fmt.Sprint(n)}})
		default:
			getAt(provider.YouFreeSearch, url.Values{"query": {req.Query}, "count": {fmt.Sprint(n)}})
		}
	default:
		return nil, fmt.Errorf("magpie can't ask %q", a.Vendor)
	}
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/json")
	ua := req.UserAgent
	if ua != "" {
		r.Header.Set("User-Agent", ua)
	}
	if a.Vendor == "you" {
		// The tag You.com asked for, to tell magpie's searches apart (#1626).
		if ua != "" {
			r.Header.Set("User-Agent", ua+" youdotcom-integration/yetone-magpie")
		} else {
			r.Header.Set("User-Agent", "youdotcom-integration/yetone-magpie")
		}
	}
	if a.Key != "" {
		switch a.Vendor {
		case "brave":
			r.Header.Set("X-Subscription-Token", a.Key)
		case "exa", "you", "tinyfish":
			r.Header.Set("X-API-Key", a.Key)
		default:
			r.Header.Set("Authorization", "Bearer "+a.Key)
		}
	}
	// The key goes to the address the API is set at (#1580) and nowhere
	// else: Go drops only Authorization on a redirect to another host,
	// never Brave's or Exa's own key headers, so such a redirect isn't
	// followed, and its answer is said as the error it is.
	var c http.Client
	if req.Client != nil {
		c = *req.Client
	}
	c.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if next.URL.Scheme != via[0].URL.Scheme || next.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}
	res, err := c.Do(r)
	if req.Tap != nil {
		res = req.Tap(ctx, r, sent, res)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("no answer in time")
		}
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 && res.StatusCode < 400 && res.Header.Get("Location") != "" {
		return nil, fmt.Errorf("%s: it sends the search on to %s, which isn't given its key; set that address instead", res.Status, res.Header.Get("Location"))
	}
	status := res.StatusCode
	var vendorMsg string
	if a.Vendor == "wsa" {
		// Tencent Cloud's error may come in Response.Error with HTTP 200.
		status, vendorMsg = wsaSearchError(b, status)
	}
	if status >= 300 {
		msg := provider.APIError(b, res.Status)
		if vendorMsg != "" {
			msg = vendorMsg
		}
		if a.Vendor == "you" {
			// You.com's error is a code ("payment_required"), its message
			// beside it the words.
			var e struct{ Message string }
			if json.Unmarshal(b, &e) == nil && e.Message != "" {
				msg = e.Message
			}
		}
		// An API that says the key back in its error doesn't get it into
		// magpie's logs or the model's turn.
		if a.Key != "" {
			msg = strings.ReplaceAll(msg, a.Key, provider.MaskSearchKey(a.Key))
		}
		if keyRefusal(status) {
			return nil, gwtool.SearchRefusedError{Status: status, Msg: msg, RetryAfter: res.Header.Get("Retry-After")}
		}
		return nil, errors.New(msg)
	}
	pages, err := readSearchAPI(a.Vendor, b, pageText)
	if err != nil {
		return nil, fmt.Errorf("unexpected reply: %w", err)
	}
	if len(pages) > n {
		pages = pages[:n]
	}
	return pages, nil
}

// keyRefusal is whether an answer's status is about the key it was asked
// with (gwtool.SearchRefusedError).
func keyRefusal(status int) bool {
	switch status {
	case 401, 402, 403, 429, 432, 433:
		return true
	}
	return false
}

// readSearchAPI reads the pages out of a search API's reply.
func readSearchAPI(vendor string, b []byte, pageText int) ([]gwtool.SearchPage, error) {
	switch vendor {
	case "you":
		return readYouSearch(b, pageText)
	case "wsa":
		return readWSASearch(b, pageText)
	}
	type result struct {
		Title       string `json:"title"`
		URL         string `json:"url"`
		Content     string `json:"content"`
		Description string `json:"description"`
		Text        string `json:"text"`
		Markdown    string `json:"markdown"`
		Snippet     string `json:"snippet"` // tinyfish
		Date        string `json:"date"`
	}
	var out struct {
		Results []result `json:"results"` // tavily, exa, searxng, tinyfish
		Web     struct {
			Results []result `json:"results"`
		} `json:"web"` // brave
		Data json.RawMessage `json:"data"` // firecrawl: {web: […]}, or […] on its v1
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	rs := out.Results
	switch vendor {
	case "brave":
		rs = out.Web.Results
	case "firecrawl":
		var v2 struct {
			Web []result `json:"web"`
		}
		if json.Unmarshal(out.Data, &v2) != nil || v2.Web == nil {
			json.Unmarshal(out.Data, &rs)
		} else {
			rs = v2.Web
		}
	}
	var pages []gwtool.SearchPage
	for _, r := range rs {
		if r.URL == "" {
			continue
		}
		text := r.Content
		for _, t := range []string{r.Text, r.Description, r.Markdown, r.Snippet} {
			if text == "" {
				text = t
			}
		}
		title := searchPlain(r.Title)
		if title == "" {
			title = r.URL
		}
		pages = append(pages, gwtool.SearchPage{Title: title, URL: r.URL, Text: clipText(searchPlain(text), pageText), Age: r.Date})
	}
	return pages, nil
}

// wsaCntFor is the Cnt Yuanbao Search is asked for to find n pages: the
// fewest of the 10/20/30/40/50 it takes that covers n.
func wsaCntFor(n int) int { return min(max((n+9)/10*10, 10), 50) }

// wsaSearchError is the status a Yuanbao Search (Tencent Cloud) reply
// stands for, and its error's words.
func wsaSearchError(b []byte, status int) (int, string) {
	var out struct {
		Response struct {
			Error *struct{ Code, Message string }
		}
	}
	if json.Unmarshal(b, &out) != nil || out.Response.Error == nil || out.Response.Error.Code == "" {
		return status, ""
	}
	e := out.Response.Error
	msg := strings.TrimSpace(e.Code + " " + e.Message)
	code, _, _ := strings.Cut(e.Code, ".")
	switch code {
	case "AuthFailure", "UnauthorizedOperation", "ResourceNotFound":
		return 403, msg
	case "ResourceUnavailable", "LimitExceeded", "ResourceInsufficient":
		return 402, msg
	case "RequestLimitExceeded":
		return 429, msg
	}
	if status < 300 {
		status = 502
	}
	return status, msg
}

// readWSASearch reads Yuanbao Search's reply: Response.Pages, each page
// a JSON object in a string.
func readWSASearch(b []byte, pageText int) ([]gwtool.SearchPage, error) {
	var out struct {
		Response *struct {
			Pages []string
		}
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Response == nil || out.Response.Pages == nil {
		return nil, errors.New("no Response.Pages in it")
	}
	var pages []gwtool.SearchPage
	for _, s := range out.Response.Pages {
		var h struct {
			Title, URL, Date, Passage, Content string
		}
		if json.Unmarshal([]byte(s), &h) != nil || h.URL == "" {
			continue
		}
		text := h.Passage
		if strings.TrimSpace(searchPlain(text)) == "" || searchPlain(text) == searchPlain(h.Title) {
			if c := searchPlain(h.Content); c != "" {
				text = h.Content
			}
		}
		title := searchPlain(h.Title)
		if title == "" {
			title = h.URL
		}
		pages = append(pages, gwtool.SearchPage{Title: title, URL: h.URL, Text: clipText(searchPlain(text), pageText), Age: h.Date})
	}
	return pages, nil
}

// readYouSearch reads You.com's reply, free or keyed alike: its pages
// under results.web, then results.news.
func readYouSearch(b []byte, pageText int) ([]gwtool.SearchPage, error) {
	type hit struct {
		Title       string   `json:"title"`
		URL         string   `json:"url"`
		Description string   `json:"description"`
		Snippets    []string `json:"snippets"`
		PageAge     string   `json:"page_age"`
	}
	var out struct {
		Results *struct {
			Web  []hit `json:"web"`
			News []hit `json:"news"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		return nil, errors.New("no results in it")
	}
	var pages []gwtool.SearchPage
	for _, h := range append(out.Results.Web, out.Results.News...) {
		if h.URL == "" {
			continue
		}
		text := strings.Join(h.Snippets, " ")
		if text == "" {
			text = h.Description
		}
		title := searchPlain(h.Title)
		if title == "" {
			title = h.URL
		}
		pages = append(pages, gwtool.SearchPage{Title: title, URL: h.URL, Text: clipText(searchPlain(text), pageText), Age: h.PageAge})
	}
	return pages, nil
}

var searchTags = lazyre.New(`<[^>]*>`)

func searchPlain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(searchTags.ReplaceAllString(s, ""))), " ")
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
