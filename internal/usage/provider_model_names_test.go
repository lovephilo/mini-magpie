package usage

import (
	"os"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Providers can report a deployment name in place of the requested model.
// Usage must not label that as a model swap, but must still report a genuinely
// different model or deployment variant.
func TestProviderDeploymentNamesAreNotModelSwaps(t *testing.T) {
	for _, tc := range []struct {
		sent, served string
		swapped      bool
	}{
		{"gemini-3.8-flash", "gemini-3.8-flash-n", false},
		{"gemini-3.8-flash", "gemini-3.8-flash-lite", true},
		{"grok-4.7", "grok-4.7-build", false},
		{"grok-4.7", "grok-4.7-build-fast", true},
		{"cline-pass/deepseek-v4.1-flash-1017", "vmc/deepseek-v4p1-flash-1017", false},
		{"cline-pass/deepseek-v4-pro", "vmc/deepseek-v4p1-flash", true},
	} {
		if got := Swapped(tc.sent, tc.served); got != tc.swapped {
			t.Errorf("Swapped(%q, %q) = %v, want %v", tc.sent, tc.served, got, tc.swapped)
		}
	}
}

// The ledger and Requests page must charge a deployment name as the model
// requested even when the returned name has its own, different catalog price.
func TestProviderDeploymentNamesKeepLedgerPricing(t *testing.T) {
	pageHome(t)
	prices := `{"google":{"id":"google","models":{` +
		`"gemini-3.8-flash":{"id":"gemini-3.8-flash","cost":{"input":2}},` +
		`"gemini-3.8-flash-n":{"id":"gemini-3.8-flash-n","cost":{"input":20}},` +
		`"gemini-3.8-flash-lite":{"id":"gemini-3.8-flash-lite","cost":{"input":7}}}},` +
		`"xai":{"id":"xai","models":{` +
		`"grok-4.7":{"id":"grok-4.7","cost":{"input":3}},` +
		`"grok-4.7-build":{"id":"grok-4.7-build","cost":{"input":30}},` +
		`"grok-4.7-build-fast":{"id":"grok-4.7-build-fast","cost":{"input":11}}}}}`
	if err := os.WriteFile(catalog.CachePath(), []byte(prices), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		model, served string
		cost          float64
		swapped       bool
	}{
		{"gemini-3.8-flash", "gemini-3.8-flash-n", 2, false},
		{"grok-4.7", "grok-4.7-build", 3, false},
		{"gemini-3.8-flash", "gemini-3.8-flash-lite", 7, true},
		{"grok-4.7", "grok-4.7-build-fast", 11, true},
	}
	now := time.Now()
	for i, c := range cases {
		Append(Record{Time: now.Add(-time.Duration(i) * time.Second), Provider: "relay", Model: c.model,
			Served: c.served, Input: 1_000_000, Status: 200})
	}
	ledger, _, _ := Ledger(All, Filter{})
	page := QueryPage(All, Filter{}, 0, 20)
	for _, rows := range [][]Row{ledger, page.Rows} {
		if len(rows) != len(cases) {
			t.Fatalf("got %d rows, want %d: %+v", len(rows), len(cases), rows)
		}
		for _, c := range cases {
			var found bool
			for _, r := range rows {
				if r.Served != c.served {
					continue
				}
				found = true
				if !r.Priced || r.Cost != c.cost || r.Swapped != c.swapped {
					t.Errorf("%s answered as %s: priced=%v cost=%v swapped=%v, want true %v %v",
						c.model, c.served, r.Priced, r.Cost, r.Swapped, c.cost, c.swapped)
				}
				break
			}
			if !found {
				t.Errorf("missing result for %s", c.served)
			}
		}
	}
}
