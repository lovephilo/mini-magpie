package quotahist

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestNoteMergeAndHistories(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC)
	r5 := t0.Add(5 * time.Hour)

	reads := 0
	t.Cleanup(SetOnQuotaRead(func() { reads++ }))

	NoteQuota(dir, []CardSample{{
		Provider: "codex",
		User:     "A@example.com",
		Windows:  []WindowSample{{Name: "5 hours", Used: 10, ResetsAt: &r5}},
	}}, t0)
	NoteQuota(dir, []CardSample{{
		Provider: "codex",
		User:     "A@example.com",
		Windows:  []WindowSample{{Name: "5 hours", Used: 25, ResetsAt: &r5}},
	}}, t0.Add(10*time.Minute))

	if reads != 1 {
		t.Fatalf("expected 1 disk read (write-through cache), got %d", reads)
	}

	other, _ := json.Marshal(Table{
		Key("codex", "b@example.com"): {"Weekly": {{At: t0.Add(5 * time.Minute), Left: 80}}},
	})
	if err := MergeQuota(dir, other, t0.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	hs := Histories(dir, Since("7", t0.Add(20*time.Minute)), "codex", "")
	if len(hs) != 2 {
		t.Fatalf("Histories = %+v, want 2 accounts", hs)
	}
	if len(QuotaData(dir)) == 0 {
		t.Fatal("QuotaData returned empty")
	}
}

func TestBalanceNumberCurrenciesAndTrend(t *testing.T) {
	for s, want := range map[string]float64{
		"$12.34":        12.34,
		"¥1,024.50":     1024.5,
		"12.3k credits": 12300,
	} {
		got, ok := BalanceNumber(s)
		if !ok || math.Abs(got-want) > 1e-6 {
			t.Errorf("BalanceNumber(%q) = %v, %v; want %v", s, got, ok, want)
		}
	}
	if _, ok := BalanceNumber("45%"); ok {
		t.Error("percentage should not parse as BalanceNumber")
	}

	cs := BalanceCurrencies("$11.12 · ¥-0.05")
	if len(cs) != 2 || cs[0].Sign != "$" || cs[1].N != -0.05 {
		t.Fatalf("BalanceCurrencies = %+v", cs)
	}

	dir := t.TempDir()
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	for i, bal := range []string{"$50", "$40", "$30"} {
		at := now.Add(time.Duration(i-2) * 24 * time.Hour)
		trends := NoteBalance(dir, []BalanceSample{{
			Provider: "deepseek",
			User:     "main",
			Balance:  bal,
		}}, at)
		if i == 2 {
			if trends[0] == nil || math.Abs(trends[0].PerDay-10) > 0.1 || trends[0].RunsOut == nil {
				t.Fatalf("trend = %+v", trends[0])
			}
		}
	}
}
