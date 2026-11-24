package provider

import (
	"context"
	"slices"
	"sync"
)

type warmupEntry struct {
	fns []func(context.Context)
}

var warmupGate struct {
	mu      sync.Mutex
	entries []*warmupEntry
	changed chan struct{}
}

func notifyWarmupsLocked() {
	if warmupGate.changed != nil {
		close(warmupGate.changed)
		warmupGate.changed = nil
	}
}

func warmupSnapshot() ([]*warmupEntry, <-chan struct{}) {
	warmupGate.mu.Lock()
	defer warmupGate.mu.Unlock()
	if warmupGate.changed == nil {
		warmupGate.changed = make(chan struct{})
	}
	return slices.Clone(warmupGate.entries), warmupGate.changed
}

// ServeWarmups registers background warm-up / check-in loops to run while
// the gateway holds its serving lock (RunWarmups), until the returned
// remove func is called. Calling remove stops those loops if running.
func ServeWarmups(fns ...func(context.Context)) (remove func()) {
	e := &warmupEntry{fns: slices.Clone(fns)}
	warmupGate.mu.Lock()
	warmupGate.entries = append(warmupGate.entries, e)
	notifyWarmupsLocked()
	warmupGate.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			warmupGate.mu.Lock()
			warmupGate.entries = slices.DeleteFunc(slices.Clone(warmupGate.entries), func(x *warmupEntry) bool { return x == e })
			notifyWarmupsLocked()
			warmupGate.mu.Unlock()
		})
	}
}

// WarmupsServed reports whether at least one warm-up registration is active.
func WarmupsServed() bool {
	warmupGate.mu.Lock()
	defer warmupGate.mu.Unlock()
	return len(warmupGate.entries) > 0
}

// RunWarmups runs every registered warm-up / check-in loop while ctx is
// live, dynamically starting newly registered loops and stopping removed
// ones. It blocks until ctx ends and every launched loop has returned.
func RunWarmups(ctx context.Context) {
	type running struct {
		cancel context.CancelFunc
		wg     *sync.WaitGroup
	}
	active := map[*warmupEntry]running{}
	stopOne := func(e *warmupEntry, r running) {
		r.cancel()
		r.wg.Wait()
		delete(active, e)
	}
	defer func() {
		for _, r := range active {
			r.cancel()
		}
		for _, r := range active {
			r.wg.Wait()
		}
	}()
	for {
		entries, changed := warmupSnapshot()
		want := make(map[*warmupEntry]bool, len(entries))
		for _, e := range entries {
			want[e] = true
		}
		for e, r := range active {
			if !want[e] {
				stopOne(e, r)
			}
		}
		for _, e := range entries {
			if _, ok := active[e]; ok {
				continue
			}
			loopCtx, cancel := context.WithCancel(ctx)
			wg := &sync.WaitGroup{}
			for _, fn := range e.fns {
				if fn == nil {
					continue
				}
				wg.Add(1)
				go func(run func(context.Context)) {
					defer wg.Done()
					run(loopCtx)
				}(fn)
			}
			active[e] = running{cancel: cancel, wg: wg}
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}
