package archive

// The request archive in the bucket is kept to a size, as the one on this
// computer is (archive_local.go): RequestArchiveMB, a GiB unless set. Past
// it the oldest calls are removed, down to a tenth under it. Before this
// the bucket was never pruned, and a month of whole bodies grew one by
// 18 GB (an R2 user on X).
//
// Only objects magpie made are ever removed: under the archive's folder,
// archive/<date>/<id>.json, of ArchiveName's shape. The backup, shared
// usage and anything else in the bucket are never listed or touched.
//
// The bucket is listed once the serving magpie starts (so a bucket grown
// before this is brought under the size whether the archive is on or not),
// and after that only once a tenth of the size more has been uploaded,
// counted as uploads go: one LIST page for a thousand calls, never one
// per call.

import (
	"context"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// BucketCap is how large the archive in the bucket grows, in bytes:
// settings' RequestArchiveMB, a GiB unless set.
func BucketCap() int64 {
	mb := settings.Shared().RequestArchiveMB
	if mb <= 0 {
		mb = 1024
	}
	return int64(mb) << 20
}

// bucketKept is what the archive in the bucket is known to hold.
var bucketKept struct {
	mu      sync.Mutex
	where   string // the bucket counted
	total   int64  // its bytes, as last listed and uploaded since
	known   bool
	pruning bool
	during  map[string]int64 // calls uploaded while a pass runs, by name
}

var bucketCapSlot hook.Slot[func() int64]

func currentBucketCap() int64 {
	if fn, ok := bucketCapSlot.Get(); ok {
		return fn()
	}
	return BucketCap()
}

// SetBucketCap overrides BucketCap for tests and returns a restore function.
func SetBucketCap(fn func() int64) (restore func()) {
	return bucketCapSlot.Set(fn)
}

const defaultFirstPrune = 2 * time.Minute

var firstPruneOverride atomic.Int64 // 0 = default, < 0 = immediate (0s), > 0 = duration

func currentFirstPrune() time.Duration {
	v := firstPruneOverride.Load()
	switch {
	case v == 0:
		return defaultFirstPrune
	case v < 0:
		return 0
	default:
		return time.Duration(v)
	}
}

// SetFirstPruneDelay overrides the startup delay before KeepBucketBounded
// first lists the bucket (pass 0 for immediate), returning a restore function.
func SetFirstPruneDelay(d time.Duration) (restore func()) {
	var enc int64
	if d <= 0 {
		enc = -1
	} else {
		enc = int64(d)
	}
	prev := firstPruneOverride.Swap(enc)
	return func() { firstPruneOverride.Store(prev) }
}

// KeepBucketBounded brings the archive in the bucket under its size
// once the serving magpie has started, for a bucket grown before the size
// was kept: on or off, the archive's own objects past the size go.
func KeepBucketBounded(ctx context.Context) {
	t := time.NewTimer(currentFirstPrune())
	defer t.Stop()
	select {
	case <-ctx.Done():
		return
	case <-t.C:
	}
	b, ok := Bucket()
	if !ok || b == nil {
		return
	}
	if k, ok := b.(Keeper); ok {
		pruneBucketArchive(ctx, k, "")
	}
}

// BucketAdded counts n bytes just uploaded at kept, and starts a pass that
// removes the oldest calls when the count is past the size, or not known.
// If pending is non-nil, any background prune pass is tracked on it.
func BucketAdded(k Keeper, kept string, n int64, pending *sync.WaitGroup) {
	bucketKept.mu.Lock()
	if bucketKept.where != k.Where() {
		bucketKept.where, bucketKept.known = k.Where(), false
	}
	if bucketKept.pruning {
		// the running pass counts it once it ends, unless its listing had
		// it already
		bucketKept.during[kept] = n
		bucketKept.mu.Unlock()
		return
	}
	if bucketKept.known {
		bucketKept.total += n
		if bucketKept.total <= currentBucketCap() {
			bucketKept.mu.Unlock()
			return
		}
	}
	bucketKept.mu.Unlock()
	// its own goroutine: a bucket of tens of thousands of calls takes a
	// while to bring under the size, and uploads go on meanwhile
	if pending != nil {
		pending.Add(1)
	}
	go func() {
		if pending != nil {
			defer pending.Done()
		}
		pruneBucketArchive(context.Background(), k, kept)
	}()
}

// pruneBucketArchive lists the archive in k and removes its oldest calls
// past the size, down to a tenth under it; never kept, the call just
// uploaded. One pass at a time: a call uploaded during one is counted
// after it when its listing didn't have it, and another pass runs only
// when that brings the count past the size. Before, any upload during a
// pass ran another, which mostly listed a bucket the first had just
// listed: on one CPU a LIST per three calls, not per tenth of the size.
func pruneBucketArchive(ctx context.Context, k Keeper, kept string) {
	bucketKept.mu.Lock()
	if bucketKept.pruning {
		bucketKept.mu.Unlock()
		return
	}
	bucketKept.pruning, bucketKept.during = true, map[string]int64{}
	bucketKept.mu.Unlock()
	for {
		total, listed, err := pruneBucketOnce(ctx, k, kept)
		bucketKept.mu.Lock()
		if err != nil {
			log.Printf("request archive: keeping %s under %d MiB: %v", k.Where(), currentBucketCap()>>20, err)
			// counted as known all the same, so a bucket that can't be
			// listed is tried again only a tenth of the size later, not
			// on every upload
		}
		unlisted := false
		for name, n := range bucketKept.during {
			if !listed[name] {
				total += n
				unlisted, kept = true, name
			}
		}
		bucketKept.during = map[string]int64{}
		bucketKept.where, bucketKept.total, bucketKept.known = k.Where(), total, true
		if !unlisted || total <= currentBucketCap() || err != nil || ctx.Err() != nil {
			bucketKept.pruning, bucketKept.during = false, nil
			bucketKept.mu.Unlock()
			return
		}
		bucketKept.mu.Unlock()
	}
}

type bucketCall struct {
	name string
	size int64
}

// pruneBucketOnce is one pass: the archive's bytes after it, and the
// calls its listing had.
func pruneBucketOnce(ctx context.Context, k Keeper, kept string) (int64, map[string]bool, error) {
	var calls []bucketCall
	var total int64
	listed := map[string]bool{}
	err := k.Each(ctx, "archive/", func(name string, size int64) {
		if !IsObject(name) {
			return // not one magpie made: never counted, never removed
		}
		calls = append(calls, bucketCall{name, size})
		listed[name] = true
		total += size
	})
	if err != nil {
		return total, listed, err
	}
	most := currentBucketCap()
	if total <= most {
		return total, listed, nil
	}
	// "archive/<date>/<HHMMSS>-…" sorts by when the call was made
	sort.Slice(calls, func(i, j int) bool { return calls[i].name < calls[j].name })
	goal := most - most/10
	var gone []bucketCall
	for _, c := range calls {
		if total <= goal {
			break
		}
		if c.name == kept {
			continue
		}
		gone = append(gone, c)
		total -= c.size
	}
	// a few at a time: a bucket grown to tens of GB has tens of thousands
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		back    int64 // the bytes of calls not removed after all
		lastErr error
	)
	jobs := make(chan bucketCall)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				err := k.Delete(cctx, c.name)
				cancel()
				if err != nil {
					mu.Lock()
					back += c.size
					lastErr = err
					mu.Unlock()
				}
			}
		}()
	}
	var unsent int64
	for i, c := range gone {
		if ctx.Err() != nil {
			for _, r := range gone[i:] {
				unsent += r.size
			}
			break
		}
		jobs <- c
	}
	close(jobs)
	wg.Wait()
	back += unsent
	if ctx.Err() != nil {
		return total + back, listed, ctx.Err()
	}
	if len(gone) > 0 && back == 0 {
		log.Printf("request archive: removed the %d oldest calls in %s, kept under %d MiB", len(gone), k.Where(), most>>20)
	}
	return total + back, listed, lastErr
}
