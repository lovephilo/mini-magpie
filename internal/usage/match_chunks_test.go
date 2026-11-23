package usage

import (
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

// Matching the gateway's calls to the session files' decodes only the
// files whose sessions or request ids the gateway names, and matches as
// reading every file did (#2278).
func TestMatchOpensOnlyNamedChunks(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		rng := rand.New(rand.NewSource(seed))
		now := time.Now().Truncate(time.Second)
		gateway := &rowChunk{}
		var locals []*rowChunk
		named := map[*rowChunk]bool{}
		for s := range 12 {
			session := fmt.Sprint("session-", s)
			local := &rowChunk{Source: sessions.CallSource{Path: "/local/" + session}}
			for i := range 60 {
				r := Record{Time: now.Add(time.Duration(rng.Intn(20)) * time.Second), Agent: "claude", Provider: "relay", Session: session, Input: rng.Intn(3), Output: rng.Intn(2), Millis: 1000}
				if i%4 == 0 {
					r.RequestID = fmt.Sprint(session, "-", i)
				}
				if i%5 == 0 {
					r.Status = 500
				}
				if s < 4 { // the gateway has calls of four sessions
					gateway.add(Row{Record: r}, "", int64(len(gateway.Rows)), false)
				}
				if s == 0 && i == 0 { // its call is named in another session's file
					r.RequestID = ""
				}
				if s == 5 && i == 0 {
					r.RequestID = "session-0-0"
				}
				r.Time = r.Time.Add(time.Duration(rng.Intn(5)-2) * time.Second)
				local.add(Row{Record: r, Source: "log"}, "", int64(i), r.Failed())
			}
			local.serial = nextChunkSerial()
			locals = append(locals, local)
			if s < 4 || s == 5 {
				named[local] = true
			}
		}
		for _, since := range []time.Time{{}, now.Add(5 * time.Second)} {
			var opened []*rowChunk
			matchOpening = func(c *rowChunk) { opened = append(opened, c) }
			got := refMap(matchedBlocks([]*rowChunk{gateway}, locals, nil, since, false))
			matchOpening = nil
			want := matchedLocalLegacy(gateway, locals, nil, since)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("seed %d: %d matches, want %d", seed, len(got), len(want))
			}
			for _, c := range opened {
				if !named[c] {
					t.Fatalf("seed %d: matching decoded %s, whose sessions and ids the gateway never named", seed, c.Source.Path)
				}
			}
			if since.IsZero() && len(opened) == 0 {
				t.Fatalf("seed %d: matching decoded no chunk", seed)
			}
		}
	}
	t.Cleanup(func() { matchOpening = nil })
}

func TestMatchByIDAllocatesNoSliceAnID(t *testing.T) {
	const n = 4000
	now := time.Now().Truncate(time.Second)
	gateway, local := &rowChunk{}, &rowChunk{Source: sessions.CallSource{Path: "/local/s"}}
	for i := range n {
		r := Record{Time: now.Add(-time.Duration(i) * time.Second), Agent: "claude", Provider: "relay", Session: "s", Input: 1 + i%7, Output: 1, Millis: 1000, RequestID: fmt.Sprint("req-", i)}
		gateway.add(Row{Record: r}, "", int64(i), false)
		if i%3 == 0 {
			r.RequestID = fmt.Sprint("req-", i/3) // a later call names an earlier id again
		}
		local.add(Row{Record: r, Source: "log"}, "", int64(i), false)
	}
	local.serial = nextChunkSerial()
	got := refMap(matchedBlocks([]*rowChunk{gateway}, []*rowChunk{local}, nil, time.Time{}, false))
	if want := matchedLocalLegacy(gateway, []*rowChunk{local}, nil, time.Time{}); !reflect.DeepEqual(got, want) {
		t.Fatalf("%d matches, want %d", len(got), len(want))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	matchedBlocks([]*rowChunk{gateway}, []*rowChunk{local}, nil, time.Time{}, false)
	runtime.ReadMemStats(&after)
	if mallocs := after.Mallocs - before.Mallocs; mallocs > n/10 {
		t.Fatalf("matching %d calls by id made %d allocations", n, mallocs)
	}
}
