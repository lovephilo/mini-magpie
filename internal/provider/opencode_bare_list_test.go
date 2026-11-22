package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// refusedList answers only when the request carries no API key.
type refusedList struct {
	mu    sync.Mutex
	keyed []string // the list URLs asked with a key
	bare  []string // the list URLs asked without one
}

func (f *refusedList) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
	}
	h := http.Header{"Content-Type": {"application/json"}}
	u := r.URL.String()
	keyed := r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != ""
	f.mu.Lock()
	if keyed {
		f.keyed = append(f.keyed, u)
	} else {
		f.bare = append(f.bare, u)
	}
	f.mu.Unlock()
	if keyed {
		return &http.Response{
			StatusCode: 401, Header: h, Request: r,
			Body: io.NopCloser(strings.NewReader(`{"error":{"message":"Invalid API key"}}`)),
		}, nil
	}
	return &http.Response{
		StatusCode: 200, Header: h, Request: r,
		Body: io.NopCloser(strings.NewReader(`{"data":[` +
			`{"id":"beam-free","name":"Beam Free"},` +
			`{"id":"iceman-contributor-free","name":"Iceman Contributor"},` +
			`{"id":"glm-5.3","name":"GLM 5.3"}]}`)),
	}, nil
}

// A refused list keeps its error instead of using a public model list.
func TestRefusedModelListDoesNotRetryWithoutKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f := &refusedList{}
	oldT := http.DefaultClient.Transport
	http.DefaultClient.Transport = f
	t.Cleanup(func() { http.DefaultClient.Transport = oldT })

	p := Provider{ID: "relay", Name: "Relay", Key: "expired", Chat: "https://relay.test/v1"}
	if _, err := p.fetch(context.Background()); err == nil {
		t.Fatal("a refused list at another host should fail as before")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bare) != 0 {
		t.Fatalf("asked bare at another host: %v", f.bare)
	}
}
