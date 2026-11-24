package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/transport"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// edgeVendor is #5182's Google edge: the connection the first request
// came on is refused for where it comes from, every request on it after
// too, whatever account it carries, while a request on any other
// connection is answered. conns lists each request's connection, in the
// order they came.
type edgeVendor struct {
	srv   *httptest.Server
	mu    sync.Mutex
	bad   string
	conns []string
	who   []string
	// refuse is the refusal the bad connection answers
	refuse string
}

func newEdgeVendor(t *testing.T, h2 bool, refuse string) *edgeVendor {
	v := &edgeVendor{refuse: refuse}
	v.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		v.mu.Lock()
		if v.bad == "" {
			v.bad = r.RemoteAddr
		}
		v.conns = append(v.conns, r.RemoteAddr)
		v.who = append(v.who, who)
		bad := r.RemoteAddr == v.bad
		v.mu.Unlock()
		if bad {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, v.refuse)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, sse(
			fmt.Sprintf(`data: {"id":"c","choices":[{"delta":{"content":%q}}]}`, "from "+who),
			`data: {"id":"c","choices":[{"delta":{},"finish_reason":"stop"}]}`, `data: [DONE]`))
	}))
	v.srv.EnableHTTP2 = h2
	v.srv.StartTLS()
	t.Cleanup(v.srv.Close)
	return v
}

func (v *edgeVendor) asked() (conns, who []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.conns...), append([]string(nil), v.who...)
}

// trustVendor has the gateway's transports, made after it, trust v's
// certificate.
func trustVendor(t *testing.T, v *httptest.Server) {
	pool := x509.NewCertPool()
	pool.AddCert(v.Certificate())
	t.Cleanup(transport.SetUpstreamTLS(&tls.Config{RootCAs: pool, ServerName: "127.0.0.1"}))
}

// #5182: the gateway's own transport (upstreamTransport) doesn't send a
// request on the connection a vendor refused one on for where it comes
// from; a refusal of another kind keeps its connection, as any reply's.
// Over HTTP/2, as Google's front speaks, and HTTP/1.1.
func TestRegionRefusalDropsItsConnection(t *testing.T) {
	for _, h2 := range []bool{true, false} {
		for _, tc := range []struct {
			name, refuse string
			fresh        bool
		}{
			{"region", googleRegion400, true},
			{"other 400", `{"error":{"code":400,"message":"Request contains an invalid argument.","status":"INVALID_ARGUMENT"}}`, false},
		} {
			t.Run(fmt.Sprintf("h2=%v/%s", h2, tc.name), func(t *testing.T) {
				fresh(t)
				v := newEdgeVendor(t, h2, tc.refuse)
				trustVendor(t, v.srv)
				s := New()
				u := "https://" + v.srv.Listener.Addr().String() + "/chat/completions"
				ask := func() (int, string) {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(`{}`))
					req.Header.Set("Authorization", "Bearer u@example.com")
					res, err := s.client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer res.Body.Close()
					b, _ := io.ReadAll(res.Body)
					if h2 && res.ProtoMajor != 2 || !h2 && res.ProtoMajor != 1 {
						t.Fatalf("spoken %s", res.Proto)
					}
					return res.StatusCode, string(b)
				}
				if code, body := ask(); code != 400 {
					t.Fatalf("first request: %d %s", code, body)
				}
				code, body := ask()
				conns, _ := v.asked()
				if len(conns) != 2 {
					t.Fatalf("asked on %v", conns)
				}
				if tc.fresh {
					if conns[1] == conns[0] {
						t.Fatalf("the request after the region refusal went on the refused connection %s: %d %s", conns[0], code, body)
					}
					if code != 200 {
						t.Fatalf("the new connection: %d %s", code, body)
					}
				} else if conns[1] != conns[0] {
					t.Fatalf("a plain 400 dropped its connection: %v", conns)
				}
			})
		}
	}
}

func regionProvider(t *testing.T, base string, keys ...string) {
	t.Helper()
	p := provider.Provider{ID: "region", Name: "Region test", Chat: base, Key: keys[0], Models: []string{"m"}, Routing: provider.Ordered}
	for _, key := range keys[1:] {
		p.Keys = append(p.Keys, provider.KeyAccount{Key: key})
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
}

// A connection can be the cause of a regional refusal. The gateway tries
// another key, or retries its only key, on a fresh connection.
func TestRegionRefusalRetriesOnANewConnection(t *testing.T) {
	for _, keys := range [][]string{{"key-a"}, {"key-a", "key-b"}} {
		t.Run(fmt.Sprintf("%d keys", len(keys)), func(t *testing.T) {
			fresh(t)
			v := newEdgeVendor(t, true, googleRegion400)
			trustVendor(t, v.srv)
			regionProvider(t, v.srv.URL, keys...)
			s := New()
			code, out := postAs(t, s, "", regionRequest(false))
			conns, who := v.asked()
			want := []string{keys[0], keys[len(keys)-1]}
			if code != 200 || !strings.Contains(out, "from "+want[1]) || !slices.Equal(who, want) || conns[0] == conns[1] {
				t.Fatalf("status %d, reply %s, tried %v on %v; want %v on separate connections", code, out, who, conns, want)
			}
			tries := lastRoute(s).Tries
			if len(tries) != 2 || tries[0].Status != http.StatusBadRequest || tries[1].Status != http.StatusOK {
				t.Fatalf("tries: %+v", tries)
			}
			if rest, ok := restOf(tries[0].ID); ok {
				t.Fatalf("the refused key rests: %+v", rest)
			}
		})
	}
}

func regionRequest(stream bool) string {
	return fmt.Sprintf(`{"model":"region/m","stream":%t,"messages":[{"role":"user","content":"hi"}]}`, stream)
}

// Repeated regional refusals describe the model, so a third key is left
// alone and the first two stay available for other requests.
func TestRegionRefusalOfTheModelEndsAfterOneMoreAsk(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			fresh(t)
			var mu sync.Mutex
			var who []string
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				mu.Lock()
				who = append(who, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, googleRegion400)
			}))
			t.Cleanup(up.Close)
			regionProvider(t, up.URL, "key-a", "key-b", "key-c")
			s := New()
			code, out := postAs(t, s, "", regionRequest(stream))
			if code != http.StatusBadRequest || !strings.Contains(out, "User location is not supported") {
				t.Fatalf("status %d: %s", code, out)
			}
			mu.Lock()
			asked := slices.Clone(who)
			mu.Unlock()
			if !slices.Equal(asked, []string{"key-a", "key-b"}) {
				t.Fatalf("asked %v, want the first two keys", asked)
			}
			for _, tried := range lastRoute(s).Tries {
				if rest, ok := restOf(tried.ID); ok {
					t.Fatalf("%s rests: %+v", tried.ID, rest)
				}
			}
		})
	}
}

// regionNote names the model and the vendor for a region refusal, and
// nothing for another 400 or a success that quotes the words.
func TestRegionNote(t *testing.T) {
	if n := regionNote("gemini-3.8-flash", 400, []byte(googleRegion400)); !strings.Contains(n, "Google doesn't serve gemini-3.8-flash") {
		t.Fatalf("Google's: %q", n)
	}
	if n := regionNote("gpt-5", 403, []byte(`{"error":{"code":"unsupported_country_region_territory","message":"Country, region, or territory not supported"}}`)); !strings.HasPrefix(n, "the vendor doesn't serve gpt-5") {
		t.Fatalf("OpenAI's: %q", n)
	}
	for _, c := range []struct {
		status int
		body   string
	}{{400, `{"error":{"code":400,"message":"Request contains an invalid argument.","status":"INVALID_ARGUMENT"}}`}, {200, googleRegion400}} {
		if n := regionNote("m", c.status, []byte(c.body)); n != "" {
			t.Fatalf("%d %s: %q", c.status, c.body, n)
		}
	}
}
