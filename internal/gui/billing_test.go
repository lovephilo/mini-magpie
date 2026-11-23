package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// EV_John_Liu on X: whether a provider is on a plan or pay as you go is
// marked on Providers and on a routing group's members. /api/providers
// gives magpie's reading (billingKind) and the user's word (billing),
// the editor saves explicit billing and a group's member shows it.
func TestProviderBilling(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	do := func(method, path, body string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const endpoint = "http://127.0.0.1:9/v1"
	do("POST", "/api/provider/save", `{"id":"box","name":"Box","chat":"`+endpoint+`","key":"k","models":["m"],"billing":"plan","new":true}`, 200)
	if p, err := provider.Find("box"); err != nil || p.Billing != provider.BillingPlan || p.Chat != endpoint {
		t.Fatalf("saved provider's billing or endpoint changed: %+v %v", p, err)
	}
	if out := do("GET", "/api/providers", "", 200); !strings.Contains(out, `"billing":"plan"`) || !strings.Contains(out, `"billingKind":"plan"`) {
		t.Fatal("/api/providers doesn't give the word back")
	}
	const edit = `{"id":"box","from":"box","name":"Box","chat":"` + endpoint + `","models":["m"],"billing":`
	do("POST", "/api/provider/save", edit+`"unknown"}`, 400)
	if p, err := provider.Find("box"); err != nil || p.Billing != provider.BillingPlan {
		t.Fatalf("a refused value changed it: %+v %v", p, err)
	}
	do("POST", "/api/provider/save", edit+`""}`, 200)
	if p, err := provider.Find("box"); err != nil || p.BillingKind() != "" {
		t.Fatalf("Auto left the word: %+v %v", p, err)
	}
	do("POST", "/api/provider/save", edit+`"payg"}`, 200)
	if err := provider.SaveGroup(provider.Group{ID: "g", Name: "G", Members: []string{"box/m"}}); err != nil {
		t.Fatal(err)
	}
	for _, g := range groupsState().Groups {
		if g.ID != "g" {
			continue
		}
		if len(g.Info) != 1 || g.Info[0].Billing != provider.BillingPAYG {
			t.Fatalf("the member doesn't say its provider's billing: %+v", g.Info)
		}
		return
	}
	t.Fatal("group g not listed")
}
