package usage

import (
	"math"
	"testing"
	"time"
)

// within is a 2% histogram bin's room: a median is the middle of its bin.
func within(got, want float64) bool { return math.Abs(got-want) <= 0.02*want }

// The reported speed is the median of streamed replies.
func TestGroupSpeedIsTheMedianOfItsReplies(t *testing.T) {
	now := time.Date(2026, 11, 20, 15, 30, 0, 0, time.UTC)
	at := now.Add(-time.Hour)
	var rows []Row
	// Through the gateway: 500 replies of 1,000 tokens over 10 s after
	// their first, 100 tok/s, and 20 that stalled mid-stream for 10 minutes
	var recs []Record
	for i := 0; i < 520; i++ {
		ms := int64(10000)
		if i >= 500 {
			ms = 600000
		}
		recs = append(recs, Record{Time: at, Agent: "pi", Provider: "relay", Model: "m", Output: 1000, Millis: 1000 + ms, TTFT: 1000, Status: 200})
	}
	for _, r := range recs {
		rows = append(rows, Row{Record: r})
	}
	var sum Totals
	for _, r := range rows {
		sum.addRow(r)
	}
	if s := sum.Speed(); !within(s, 100) {
		t.Errorf("speed %v tok/s, want 100", s)
	}
	m := summarize(Today, now, recs).Models[0]
	if s := m.Speed(); !within(s, 100) {
		t.Errorf("summary: %v tok/s, want 100", s)
	}
	g := Breakdown(rows, "model")[0]
	if g.Speed() != sum.Speed() {
		t.Errorf("breakdown: %v, sum %v", g.Speed(), sum.Speed())
	}
	// two halves added up are the median of all their replies, and adding
	// leaves each half as it was
	var a, b Totals
	for i, r := range rows {
		if i%2 == 0 {
			a.addRow(r)
		} else {
			b.addRow(r)
		}
	}
	as, bs := a.Speed(), b.Speed()
	ab := a
	ab.plus(&b)
	if ab.Speed() != sum.Speed() {
		t.Errorf("halves added: %v, want %v", ab.Speed(), sum.Speed())
	}
	ab.addRow(rows[len(rows)-1])
	if a.Speed() != as || b.Speed() != bs || a.Rates.Speed.total()+b.Rates.Speed.total() != 520 {
		t.Errorf("adding changed a half: %v→%v, %v→%v", as, a.Speed(), bs, b.Speed())
	}
	// a chart's point tells the same speed as the row
	_, pts := ledgerSeriesAt(Today, rows, now)
	var p Part
	for _, pt := range pts {
		if q, ok := pt.By["model"]["m"]; ok {
			p = q
		}
	}
	if !within(p.TPS, 100) || p.speeds != nil {
		t.Errorf("chart part: %v tok/s, want 100", p.TPS)
	}
	// none counted tells none
	if (Totals{}).Speed() != 0 {
		t.Error("nothing timed")
	}
}
