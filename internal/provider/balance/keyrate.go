package balance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sub2APIKeyBilling is sub2api's endpoint for a key's group billing multiplier.
const Sub2APIKeyBilling = "/v1/sub2api/billing"

// Key rate polling intervals.
const (
	KeyRateEvery = 6 * time.Hour
	KeyRateRetry = 30 * time.Minute
	KeyRateTick  = 5 * time.Minute
)

// TopUpRateOK validates a provider's top-up rate (0 to 1000, at most four
// decimals), returning "" when valid.
func TopUpRateOK(r float64) string {
	if math.IsNaN(r) || r < 0 || r > 1000 {
		return "a top-up rate is from 0 to 1000"
	}
	if math.Abs(r*10000-math.Round(r*10000)) > 1e-6 {
		return "a top-up rate has at most four decimals, like 0.0714"
	}
	return ""
}

// KeyRateRead is one key's last polled group billing multiplier.
type KeyRateRead struct {
	Rate   float64   `json:"rate"`
	Known  bool      `json:"known,omitempty"`
	At     time.Time `json:"at"`
	Err    string    `json:"err,omitempty"`
	Origin string    `json:"origin,omitempty"`
}

var keyRates struct {
	sync.Mutex
	m    map[string]KeyRateRead
	path string
}

// KeyRatesPath returns key-rates.json inside dir.
func KeyRatesPath(dir string) string {
	return filepath.Join(dir, "key-rates.json")
}

// KeyRateKey formats the lookup key for providerID + keyID.
func KeyRateKey(providerID, keyID string) string {
	return providerID + " " + strings.ToLower(keyID)
}

func keyRatesLocked(dir string) map[string]KeyRateRead {
	path := KeyRatesPath(dir)
	if keyRates.m != nil && keyRates.path == path {
		return keyRates.m
	}
	keyRates.m, keyRates.path = map[string]KeyRateRead{}, path
	if b, err := os.ReadFile(path); err == nil {
		var saved map[string]KeyRateRead
		if json.Unmarshal(b, &saved) == nil {
			for k, v := range saved {
				keyRates.m[k] = v
			}
		}
	}
	return keyRates.m
}

func saveKeyRatesLocked(dir string) {
	b, err := json.Marshal(keyRates.m)
	if err != nil {
		return
	}
	_ = writeFileAtomic(KeyRatesPath(dir), b)
}

// MutateKeyRates lets tests inspect or adjust cached key-rate readings under
// lock.
func MutateKeyRates(dir string, fn func(m map[string]KeyRateRead)) {
	keyRates.Lock()
	defer keyRates.Unlock()
	fn(keyRatesLocked(dir))
}

// ReadKeyRate returns the last read group multiplier for providerID/keyID.
func ReadKeyRate(dir, providerID, keyID string) (float64, bool) {
	if providerID == "" || keyID == "" {
		return 0, false
	}
	keyRates.Lock()
	defer keyRates.Unlock()
	r, ok := keyRatesLocked(dir)[KeyRateKey(providerID, keyID)]
	return r.Rate, ok && r.Known
}

// IsKeyRateDue reports whether id at origin is due for a poll at now.
func IsKeyRateDue(dir, id, origin string, now time.Time) bool {
	keyRates.Lock()
	last, seen := keyRatesLocked(dir)[id]
	keyRates.Unlock()
	wait := KeyRateEvery
	if last.Err != "" {
		wait = KeyRateRetry
	}
	return !(seen && last.Origin == origin && now.Sub(last.At) < wait)
}

// RecordKeyRate persists a poll outcome (rate or masked error) for id at
// origin in dir/key-rates.json.
func RecordKeyRate(dir, id, origin string, rate float64, maskedErr string, now time.Time) {
	keyRates.Lock()
	defer keyRates.Unlock()
	m := keyRatesLocked(dir)
	r := m[id]
	if r.Origin != origin {
		r = KeyRateRead{}
	}
	r.At, r.Origin = now, origin
	if maskedErr != "" {
		r.Err = maskedErr
	} else {
		r.Rate, r.Known, r.Err = rate, true, ""
	}
	m[id] = r
	saveKeyRatesLocked(dir)
}

// KeyRatesKey hashes all known polled key rates in dir for cost-cache
// invalidation.
func KeyRatesKey(dir string) string {
	keyRates.Lock()
	defer keyRates.Unlock()
	m := keyRatesLocked(dir)
	if len(m) == 0 {
		return ""
	}
	ks := make([]string, 0, len(m))
	for k, r := range m {
		if r.Known {
			ks = append(ks, k+"="+strconv.FormatFloat(r.Rate, 'g', -1, 64))
		}
	}
	if len(ks) == 0 {
		return ""
	}
	slices.Sort(ks)
	sum := sha256.Sum256([]byte(strings.Join(ks, ";")))
	return "|rates:" + hex.EncodeToString(sum[:8])
}

type sub2APIBilling struct {
	Object                 string   `json:"object"`
	ResolvedRateMultiplier *float64 `json:"resolved_rate_multiplier"`
	GroupRateMultiplier    *float64 `json:"group_rate_multiplier"`
}

// ParseKeyBilling parses the group billing multiplier from a sub2api
// key_billing JSON payload.
func ParseKeyBilling(b []byte) (float64, error) {
	var r sub2APIBilling
	if err := json.Unmarshal(b, &r); err != nil {
		return 0, fmt.Errorf("not a sub2api billing reply: %w", err)
	}
	if r.Object != "sub2api.key_billing" {
		return 0, errors.New("not a sub2api billing reply")
	}
	rate := r.ResolvedRateMultiplier
	if rate == nil {
		rate = r.GroupRateMultiplier
	}
	if rate == nil || math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0 {
		return 0, errors.New("the reply has no rate")
	}
	return *rate, nil
}

var keyRatesPoke = make(chan struct{}, 1)

// KeepKeyRatesRead runs readDue immediately and then on each KeyRateTick or
// ReadKeyRatesSoon poke until ctx is cancelled.
func KeepKeyRatesRead(ctx context.Context, readDue func(context.Context)) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-keyRatesPoke:
		}
		readDue(ctx)
		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		t.Reset(KeyRateTick)
	}
}

// ReadKeyRatesSoon wakes KeepKeyRatesRead before its next tick.
func ReadKeyRatesSoon() {
	select {
	case keyRatesPoke <- struct{}{}:
	default:
	}
}
