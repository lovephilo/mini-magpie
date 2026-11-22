package provider

import (
	"testing"
	"time"
)

// A retained allowance reading appears in histories at its original time.
func TestKeptReadingKeepsItsTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	told := time.Now().Add(-40 * time.Minute).Truncate(time.Second)
	reset := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	q := SubscriptionQuota{Provider: "codex", User: "Kept@example.com", ReadAt: &told,
		Windows: []QuotaWindow{{Name: "5 hours", Used: 30, ResetsAt: &reset}}}
	for i := range 3 {
		q = readNow(q)
		noteQuotaHistory([]SubscriptionQuota{q}, time.Now().Add(time.Duration(i)*10*time.Minute))
	}
	pts := lineOf(t, QuotaHistories(told.Add(-time.Hour), "", ""), "kept@example.com", "5 hours")
	if len(pts) != 1 || !pts[0].At.Equal(told.UTC()) || pts[0].Left != 70 {
		t.Fatalf("history = %+v, want one point at %v", pts, told)
	}
	if r := quotaReport([]SubscriptionQuota{q}, nil, nil, time.Now()); len(r) != 1 || r[0].ReadAt == nil || !r[0].ReadAt.Equal(told) {
		t.Fatalf("report = %+v", r)
	}

	// a reading just made is stamped now; a failed one or one kept from
	// before isn't
	if q := readNow(SubscriptionQuota{Provider: "codex", Windows: []QuotaWindow{{Name: "5 hours", Used: 1}}}); q.ReadAt == nil || time.Since(*q.ReadAt) > time.Minute {
		t.Errorf("a new reading: %+v", q)
	}
	if q := readNow(SubscriptionQuota{Provider: "codex", Error: "401"}); q.ReadAt != nil {
		t.Errorf("a failed reading was stamped: %+v", q)
	}
	if q := readNow(SubscriptionQuota{Provider: "codex", AsOf: &told, Windows: []QuotaWindow{{Name: "5 hours"}}}); q.ReadAt != nil {
		t.Errorf("a kept reading was stamped: %+v", q)
	}
}
