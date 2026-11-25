package balance

import (
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/quotahist"
)

func TestExprReadPathAndParts(t *testing.T) {
	body := []byte(`{"data":{"quota":2500000,"items":[{"status":"active","used":3,"cap":10},{"status":"off","used":9,"cap":10},{"status":"active","used":2,"cap":10}]}}`)
	got, err := ReadPath(body, NewAPIQuotaPath)
	if err != nil || got != "$5.00" {
		t.Fatalf("ReadPath(%q) = %q, %v; want $5.00", NewAPIQuotaPath, got, err)
	}
	parts, err := ReadParts(body, "active: sum(data.items[status=active].used) / sum(data.items[status=active].cap) %; count: count(data.items[status=active])")
	if err != nil {
		t.Fatalf("ReadParts error: %v", err)
	}
	if len(parts) != 2 || parts[0].Text != "25%" || parts[0].Percent == nil || *parts[0].Percent != 25 || parts[1].Text != "2.00" {
		t.Fatalf("unexpected parts: %+v", parts)
	}
}

func TestOwnBalanceRefillAndExpiring(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, loc)
	t.Cleanup(SetOwnNow(func() time.Time { return now }))
	t.Cleanup(SetKeySpent(func(_ string, start time.Time) float64 {
		if start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, loc)) {
			return 6.0
		}
		return 0
	}))
	b, err := ParseOwnBalance("$20")
	if err != nil || b == nil {
		t.Fatalf("ParseOwnBalance: %v", err)
	}
	r, err := ParseRefill("monthly:1")
	if err != nil || r == nil {
		t.Fatalf("ParseRefill: %v", err)
	}
	b.At = time.Date(2026, 10, 10, 0, 0, 0, 0, loc)
	b.Refill = r
	est := ComputeEstimate(*b, "k1")
	if est.Left == nil || *est.Left != 14.0 {
		t.Fatalf("Estimate.Left = %v, want 14.0", est.Left)
	}
}

func TestSpendCapAndSharedBalance(t *testing.T) {
	c, err := ParseSpendCap("$15.5", "monthly")
	if err != nil || c == nil || c.Period != SpendMonth || c.USD != 15.5 {
		t.Fatalf("ParseSpendCap = %+v, %v", c, err)
	}
	t0 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	h := quotahist.BalanceTable{
		quotahist.Key("p", "k1"): {{At: t0, Amount: 10}, {At: t0.Add(time.Minute), Amount: 8}},
		quotahist.Key("p", "k2"): {{At: t0, Amount: 10}, {At: t0.Add(2 * time.Minute), Amount: 8}},
	}
	owners := ShareCards([]SharedCard{
		{Provider: "p", User: "k1", Balance: "$8.00", WideBalance: true},
		{Provider: "p", User: "k2", Balance: "$8.00", WideBalance: true},
	}, h)
	if owners[0] != "k1" || owners[1] != "k1" {
		t.Fatalf("ShareCards = %v, want [k1 k1]", owners)
	}
}

func TestWalletSpendAndKeyRates(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	s1 := NoteWalletSpend(dir, "p/u/w", 100, nil, 0, t0)
	s2 := NoteWalletSpend(dir, "p/u/w", 75, nil, 0, t0.Add(time.Minute))
	if s1.Spent != 0 || s2.Spent != 25 {
		t.Fatalf("wallet spend = %v, %v; want 0, 25", s1.Spent, s2.Spent)
	}
	RecordKeyRate(dir, KeyRateKey("p", "k1"), "https://relay.example", 0.5, "", t0)
	rate, ok := ReadKeyRate(dir, "p", "k1")
	if !ok || rate != 0.5 {
		t.Fatalf("ReadKeyRate = %v, %v; want 0.5, true", rate, ok)
	}
}
