package provider

import "testing"

func TestBillingKind(t *testing.T) {
	cases := []struct {
		name string
		p    Provider
		want string
	}{
		{"added by its address", Provider{Chat: "https://x.example/v1", Key: "k"}, ""},
		{"signed-in account", Provider{ID: "codex", Account: &Account{}}, BillingPlan},
		{"user says pay as you go", Provider{ID: "codex", Account: &Account{}, Billing: BillingPAYG}, BillingPAYG},
		{"user says plan", Provider{Chat: "https://x.example/v1", Billing: BillingPlan}, BillingPlan},
	}
	for _, c := range cases {
		if got := c.p.BillingKind(); got != c.want {
			t.Errorf("%s: BillingKind = %q, want %q", c.name, got, c.want)
		}
	}
}
