package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Search APIs receive masked queries and the caller sees its original
// values in the returned results.
func TestSearchQueryMasked(t *testing.T) {
	const phone = "13812345678"
	query := "who called from " + phone

	fresh(t)
	if err := settings.Save(settings.Settings{RedactPersonal: true}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		mu.Lock()
		asked = append(asked, q)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(map[string]any{"results": []map[string]any{{"title": "Directory", "url": "https://example.com/", "content": "Results for " + q}}})
		w.Write(b)
	}))
	defer api.Close()
	if err := provider.SetSearchAPI(provider.SearchAPI{Vendor: "searxng", URL: api.URL}); err != nil {
		t.Fatal(err)
	}
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"web_search","arguments":{"query":"` + query + `"}}}`
	m := readMCP(t, mcpPost(lanGuard(New().Handler()), "127.0.0.1:50000", call))
	mu.Lock()
	if len(asked) != 1 || strings.Contains(asked[0], phone) || !strings.Contains(asked[0], "{{PHONE_") {
		t.Fatalf("the search API was asked %q", asked)
	}
	mu.Unlock()
	if m.Result.IsError || len(m.Result.Content) != 1 || !strings.Contains(m.Result.Content[0].Text, "Results for "+query) {
		t.Fatalf("the agent got %+v", m)
	}

}
