package stats

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPluginCountsReadOnly(t *testing.T) {
	var methods []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		w.Write([]byte(`{"plugins":{"@magpie-community/opencode-cursor-auth":{"users":42,"likes":9}},"servers":{"context7":{"users":120}}}`))
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_SITE_HOST", srv.URL)

	got, err := PluginCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) != 1 || methods[0] != http.MethodGet || paths[0] != "/api/plugins/stats" {
		t.Fatalf("unexpected requests: %v %v", methods, paths)
	}
	if got.Plugins["@magpie-community/opencode-cursor-auth"] != (Counts{Users: 42, Likes: 9}) {
		t.Fatalf("plugins: %+v", got.Plugins)
	}
	if got.Servers["context7"] != (Counts{Users: 120}) {
		t.Fatalf("servers: %+v", got.Servers)
	}
}

func TestPluginCountsEmptyMapsAndError(t *testing.T) {
	status := http.StatusOK
	body := `{}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_SITE_HOST", srv.URL)

	got, err := PluginCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Plugins == nil || got.Servers == nil {
		t.Fatalf("expected non-nil empty maps, got %+v", got)
	}

	status = http.StatusBadGateway
	if _, err := PluginCounts(context.Background()); err == nil {
		t.Fatal("expected error on non-2xx response")
	}
}
