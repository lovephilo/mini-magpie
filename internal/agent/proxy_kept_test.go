package agent

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

const corpProxy = "https://ai.corp.example/magpie"
const localProxy = "http://127.0.0.1:8788/claude-code-anthropic/cc-7f3a9e"

func fakeMagpieAt(t *testing.T, answers map[string]bool) func() []string {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	was := magpieAt
	magpieAt = func(base string) (bool, bool) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, base)
		return answers[base], true
	}
	t.Cleanup(func() { magpieAt = was })
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), asked...) }
}

func TestReverseProxyIsStillMagpie(t *testing.T) {
	t.Run("nginx", func(t *testing.T) { reverseProxyIsStillMagpie(t, corpProxy) })
	t.Run("local", func(t *testing.T) { reverseProxyIsStillMagpie(t, localProxy) })
}

func reverseProxyIsStillMagpie(t *testing.T, proxy string) {
	t.Setenv("MAGPIE_ADDR", "")
	syncHome(t)
	setPort(t, 3591)
	a := mustFind(t, "pi")
	mustApply(t, a, "model", "magpie/relay/glm-4.6")
	models := filepath.Join(a.Dir, "models.json")
	const key = "providers.magpie.baseUrl"
	want := proxy + "/v1"
	if err := edit.SetJSON(models, edit.KV{Path: key, Value: want}); err != nil {
		t.Fatal(err)
	}
	asked := fakeMagpieAt(t, map[string]bool{proxy: true})
	if msg := a.Check(); msg != "" || a.Drift() != nil {
		t.Fatalf("Pi behind %s: check=%q, drift=%+v", proxy, msg, a.Drift())
	}
	for _, base := range asked() {
		if base != proxy {
			t.Errorf("probed %s, want %s", base, proxy)
		}
	}
	fakeMagpieAt(t, nil)
	if msg := a.Check(); msg == "" {
		t.Error("Pi accepted an address that reaches another service")
	}

	fakeMagpieAt(t, map[string]bool{proxy: true})
	if err := provider.Save(provider.Provider{ID: "added", Name: "Added", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m2"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	if got, _ := edit.GetJSON(models, key); got != want {
		t.Errorf("base URL after sync = %q, want %q", got, want)
	}
	if !strings.Contains(readFile(models), `"added/m2"`) {
		t.Error("sync did not add the new model")
	}
}

func TestMagpieProbe(t *testing.T) {
	gw := gateway.New().Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/magpie/"):
			r.URL.Path = strings.TrimPrefix(r.URL.Path, "/magpie")
			gw.ServeHTTP(w, r)
		case r.URL.Path == "/broken/":
			w.WriteHeader(502)
			w.Write([]byte(`{"name":"magpie"}`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"message":"not found"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	for base, want := range map[string]bool{
		srv.URL + "/magpie":  true,
		srv.URL + "/magpie/": true,
		srv.URL + "/relay":   false,
		srv.URL + "/broken":  false,
		"http://127.0.0.1:1": false,
	} {
		if got := realMagpieProbe(base); got != want {
			t.Errorf("%s: %v, want %v", base, got, want)
		}
	}
}

func TestAwayPath(t *testing.T) {
	g := "http://127.0.0.1:3591"
	for _, c := range []struct{ was, data, want string }{
		{`{"u":"https://x.example/magpie"}`, `{"u":"` + g + `"}`, "/magpie"},
		{`{"u":"https://x.example/magpie/v1"}`, `{"u":"` + g + `/v1"}`, "/magpie"},
		{`{"u":"https://x.example/magpie","v":"https://x.example/magpie/v1"}`, `{"u":"` + g + `","v":"` + g + `/v1"}`, "/magpie"},
		{`{"u":"https://x.example","v":"https://x.example/v1"}`, `{"u":"` + g + `","v":"` + g + `/v1"}`, ""},
		{`{"u":"https://x.example/v1"}`, `{"u":"` + g + `/v1"}`, ""},
		{`{"u":"https://x.example/a/v1","v":"https://x.example/b/v1"}`, `{"u":"` + g + `/v1","v":"` + g + `/v1"}`, ""},
	} {
		if got := awayPath([]byte(c.was), []byte(c.data), g, "https://x.example"); got != c.want {
			t.Errorf("%s: %q, want %q", c.was, got, c.want)
		}
	}
}
