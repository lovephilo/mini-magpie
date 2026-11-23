package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agentenv"
)

// A key's balance retains its last reading during a temporary failure.
func TestKeyQuotasKeepLast(t *testing.T) {
	isolate(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("PATH", h)
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	restart := func() {
		lastQuotas.Lock()
		lastQuotas.m, lastQuotas.loaded = nil, false
		lastQuotas.Unlock()
		ForgetBalances()
	}
	restart()
	t.Cleanup(restart)
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() || r.Header.Get("Authorization") != "Bearer sk-plan-a" {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":{"message":"Couldn't verify your credit balance just now"}}`))
			return
		}
		switch r.URL.Path {
		case "/v1/balance":
			w.Write([]byte(`{"balance":46.2}`))
		default:
			t.Errorf("asked %s%s", r.Header.Get("X-Host"), r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = rewrite{srv}
	t.Cleanup(func() { http.DefaultClient.Transport = old })

	for _, p := range []Provider{
		{ID: "plan", Name: "Plan", Key: "sk-plan-a", Chat: "https://api.minimaxi.com/v1",
			BalanceURL: "https://api.minimaxi.com/v1/balance", BalancePath: "$balance"},
		{ID: "plan-new", Name: "Never read", Key: "sk-plan-b", Chat: "https://api.minimaxi.com/v1",
			BalanceURL: "https://api.minimaxi.com/v1/balance", BalancePath: "$balance"},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]SubscriptionQuota {
		ForgetBalances()
		bals := map[string]SubscriptionQuota{}
		for _, q := range KeyBalances(context.Background()) {
			bals[q.Provider] = q
		}
		return bals
	}

	bals := read()
	if q := bals["plan"]; q.Balance != "$46.20" || q.AsOf != nil {
		t.Fatalf("balance read: %+v", q)
	}

	down.Store(true)
	lastQuotas.Lock()
	lastQuotas.m, lastQuotas.loaded = nil, false // read again from disk, as after a restart
	lastQuotas.Unlock()
	bals = read()
	if q := bals["plan"]; q.Error != "" || q.AsOf == nil || q.Balance != "$46.20" || q.Name != "Plan" {
		t.Fatalf("balance while down: %+v", q)
	}
	if q := bals["plan-new"]; q.Error == "" || q.AsOf != nil {
		t.Fatalf("balance of a key never read: %+v", q)
	}
}
