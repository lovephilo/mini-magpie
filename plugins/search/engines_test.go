package search

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/gwtool"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestAskSearchAPICrossOriginRedirectRefused(t *testing.T) {
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("key leaked to redirect target: %v", r.Header)
		io.WriteString(w, `{"results":[]}`)
	}))
	defer dst.Close()

	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dst.URL+"/search", http.StatusTemporaryRedirect)
	}))
	defer src.Close()

	_, err := AskSearchAPI(context.Background(), gwtool.SearchAPIRequest{
		API:    provider.SearchAPI{Vendor: "exa", Key: "exa-secret-1234", URL: src.URL},
		Query:  "latest go",
		Count:  3,
		Client: src.Client(),
	})
	if err == nil || !strings.Contains(err.Error(), "isn't given its key") {
		t.Fatalf("expected cross-origin redirect refusal, got %v", err)
	}
}

func TestAskSearchAPIKeyRefusalMasksKey(t *testing.T) {
	const key = "tvly-secret-99998888"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "45")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"detail":{"error":"rate limited for `+key+`"}}`)
	}))
	defer srv.Close()

	_, err := AskSearchAPI(context.Background(), gwtool.SearchAPIRequest{
		API:    provider.SearchAPI{Vendor: "tavily", Key: key, URL: srv.URL},
		Query:  "go",
		Count:  3,
		Client: srv.Client(),
	})
	var refused gwtool.SearchRefusedError
	if !errors.As(err, &refused) || refused.Status != http.StatusTooManyRequests || refused.RetryAfter != "45" {
		t.Fatalf("expected SearchRefusedError(429, 45), got %#v", err)
	}
	if strings.Contains(refused.Error(), key) {
		t.Fatalf("secret key leaked in error: %s", refused.Error())
	}
}

func TestAskSearchAPIParsesNormalizedPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/res/v1/web/search" || r.Header.Get("X-Subscription-Token") != "brave-k" {
			t.Errorf("unexpected brave request: %s %v", r.URL.Path, r.Header)
		}
		io.WriteString(w, `{"web":{"results":[{"title":"<b>Go</b> &amp; Docs","url":"https://go.dev","description":"<i>Fast</i> language"},{"title":"Second","url":"https://example.com","description":"Body"}]}}`)
	}))
	defer srv.Close()

	pages, err := AskSearchAPI(context.Background(), gwtool.SearchAPIRequest{
		API:      provider.SearchAPI{Vendor: "brave", Key: "brave-k", URL: srv.URL},
		Query:    "golang",
		Count:    1,
		PageText: 100,
		Client:   srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Title != "Go & Docs" || pages[0].Text != "Fast language" || pages[0].URL != "https://go.dev" {
		t.Fatalf("unexpected pages: %+v", pages)
	}
}
