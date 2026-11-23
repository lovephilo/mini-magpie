package hook

import (
	"sync"
	"testing"
)

func TestSlotSetGetRestore(t *testing.T) {
	var s Slot[func(int) int]
	if _, ok := s.Get(); ok || s.IsSet() {
		t.Fatal("zero Slot reported as set")
	}
	r1 := s.Set(func(n int) int { return n + 1 })
	if fn, ok := s.Get(); !ok || fn(2) != 3 {
		t.Fatalf("first Set failed: ok=%v", ok)
	}
	snap := s.Snapshot()
	r2 := s.Set(func(n int) int { return n * 10 })
	if fn, ok := s.Get(); !ok || fn(2) != 20 {
		t.Fatalf("second Set failed: ok=%v", ok)
	}
	r3 := s.Set(nil)
	if _, ok := s.Get(); ok || s.IsSet() {
		t.Fatal("Set(nil) did not clear slot")
	}
	r3()
	if fn, ok := s.Get(); !ok || fn(2) != 20 {
		t.Fatalf("restore after nil failed: ok=%v", ok)
	}
	r2()
	if fn, ok := s.Get(); !ok || fn(2) != 3 {
		t.Fatalf("restore to first failed: ok=%v", ok)
	}
	s.Set(func(n int) int { return n - 1 })
	snap()
	if fn, ok := s.Get(); !ok || fn(2) != 3 {
		t.Fatalf("Snapshot restore failed: ok=%v", ok)
	}
	r1()
	if _, ok := s.Get(); ok || s.IsSet() {
		t.Fatal("final restore did not clear slot")
	}
}

func TestSlotConcurrentReadWrite(t *testing.T) {
	var s Slot[func() int]
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func(v int) {
			defer wg.Done()
			for range 200 {
				restore := s.Set(func() int { return v })
				restore()
			}
		}(i)
		go func() {
			defer wg.Done()
			for range 200 {
				if fn, ok := s.Get(); ok {
					_ = fn()
				}
			}
		}()
	}
	wg.Wait()
}
