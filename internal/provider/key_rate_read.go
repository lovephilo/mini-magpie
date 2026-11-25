package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

const (
	sub2APIKeyBilling = balance.Sub2APIKeyBilling
	keyRateEvery      = balance.KeyRateEvery
)

// TopUpRateOK validates a provider's top-up rate.
func TopUpRateOK(r float64) string { return balance.TopUpRateOK(r) }

func keyRatesPath() string                       { return balance.KeyRatesPath(histDir()) }
func keyRateKey(providerID, keyID string) string { return balance.KeyRateKey(providerID, keyID) }

func readKeyRate(providerID, keyID string) (float64, bool) {
	return balance.ReadKeyRate(histDir(), providerID, keyID)
}

// KeyRatesKey hashes the polled group rates so cost caches invalidate on change.
func KeyRatesKey() string { return balance.KeyRatesKey(histDir()) }

// KeyGroupRate is the group rate read from the relay for keyID.
func (p Provider) KeyGroupRate(keyID string) (float64, bool) {
	return readKeyRate(p.ID, keyID)
}

func readsKeyRates(p Provider) bool {
	return p.TopUpRate > 0 && p.Account == nil && !p.Off && !p.Hidden
}

func keyRateOrigin(p Provider) string {
	if sub2APIKeyLimits(p) {
		u, _ := BalanceQuery(p)
		if pu, err := url.Parse(strings.TrimSpace(u)); err == nil && pu.Host != "" && !notProbed(pu.Hostname()) {
			return pu.Scheme + "://" + strings.ToLower(pu.Host)
		}
		return ""
	}
	if origins := probeOrigins(p); len(origins) > 0 {
		return origins[0]
	}
	return ""
}

func parseKeyBilling(b []byte) (float64, error) { return balance.ParseKeyBilling(b) }

func askKeyRate(ctx context.Context, p Provider, origin string) (float64, error) {
	ctx, cancel := context.WithTimeout(p.Via(ctx), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+sub2APIKeyBilling, nil)
	if err != nil {
		return 0, err
	}
	for k, v := range AuthHeaders(p, Chat) {
		req.Header.Set(k, v)
	}
	for k, v := range p.SentHeaders(ctx) {
		req.Header.Set(k, balance.WithKey(v, p.Key, false))
	}
	req.Header.Set("Accept", "application/json")
	res, err := Keyed(http.DefaultClient).Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 300 {
		return 0, fmt.Errorf("%s", res.Status)
	}
	return balance.ParseKeyBilling(b)
}

type keyRateJob struct {
	p      Provider
	key    string
	origin string
}

func keyRatesDue(now time.Time) []keyRateJob {
	dir := histDir()
	var jobs []keyRateJob
	for _, p := range All() {
		if !readsKeyRates(p) {
			continue
		}
		origin := keyRateOrigin(p)
		if origin == "" {
			continue
		}
		keys := []string{p.Key}
		for _, k := range p.Keys {
			if !k.Off && k.Key != "" && k.Key != p.Key {
				keys = append(keys, k.Key)
			}
		}
		for _, k := range keys {
			if k == "" {
				continue
			}
			id := balance.KeyRateKey(p.ID, keyID(k))
			if !balance.IsKeyRateDue(dir, id, origin, now) {
				continue
			}
			q := p
			q.Key = k
			jobs = append(jobs, keyRateJob{q, id, origin})
		}
	}
	return jobs
}

func readKeyRatesDue(ctx context.Context) {
	dir := histDir()
	for _, j := range keyRatesDue(time.Now()) {
		if ctx.Err() != nil {
			return
		}
		rate, err := askKeyRate(ctx, j.p, j.origin)
		maskedErr := ""
		if err != nil {
			maskedErr = Mask(j.p.Key) + ": " + strings.ReplaceAll(err.Error(), j.p.Key, Mask(j.p.Key))
		}
		balance.RecordKeyRate(dir, j.key, j.origin, rate, maskedErr, time.Now())
	}
}

// KeepKeyRatesRead periodically polls group billing rates for providers with a
// top-up rate until ctx ends.
func KeepKeyRatesRead(ctx context.Context) {
	balance.KeepKeyRatesRead(ctx, readKeyRatesDue)
}

// ReadKeyRatesSoon wakes KeepKeyRatesRead before its next tick.
func ReadKeyRatesSoon() { balance.ReadKeyRatesSoon() }
