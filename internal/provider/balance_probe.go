package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

const (
	balanceProbeHit      = balance.ProbeHitTTL
	balanceProbeMiss     = balance.ProbeMissTTL
	balanceProbeDown     = balance.ProbeDownTTL
	errBalanceUndetected = balance.ErrUndetected
)

func probesPath() string           { return balance.ProbesPath(histDir()) }
func hostOf(raw string) string     { return balance.HostOf(raw) }
func hostnameOf(raw string) string { return balance.HostnameOf(raw) }

func balanceProbeKey(origins []string, key string) string {
	return balance.ProbeKey(origins, keyTag("probe", key))
}

func probesBalance(p Provider) bool {
	if p.NoBalanceProbe || p.Account != nil || p.IsRemoteMagpie() || p.Key == "" || strings.TrimSpace(p.BalanceURL) != "" {
		return false
	}
	if hasBalanceSource(p) {
		return false
	}
	return len(probeOrigins(p)) > 0
}

func probeOrigins(p Provider) []string {
	return balance.ProbeOrigins([]string{p.Chat, p.Responses, p.Anthropic}, notProbed)
}

func notProbed(host string) bool {
	return balance.NotProbed(host, presetHosts(), isLoopback)
}

var presetHosts = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, d := range presets {
		if d.Kind != KindVendor && d.Kind != KindLocal {
			continue
		}
		bases := []string{d.Chat, d.Responses, d.Anthropic}
		for _, r := range d.Regions {
			bases = append(bases, r.Chat, r.Responses, r.Anthropic)
		}
		for _, b := range bases {
			if b != "" {
				if h := strings.ToLower(balance.HostnameOf(b)); h != "" {
					out[h] = true
				}
			}
		}
	}
	return out
})

// ForgetBalanceProbe drops what was found for p, so its balance is looked for
// again at the next read.
func ForgetBalanceProbe(p Provider) {
	p = keyQueryOf(p)
	if !probesBalance(p) {
		return
	}
	balance.ForgetProbe(histDir(), balanceProbeKey(probeOrigins(p), p.Key))
	ForgetBalances()
}

func balanceUndetected(p Provider) bool {
	if !probesBalance(p) {
		return false
	}
	return balance.Undetected(histDir(), balanceProbeKey(probeOrigins(p), p.Key))
}

func probedBalanceURL(p Provider) string {
	if !probesBalance(p) {
		return ""
	}
	return balance.ProbedURL(histDir(), balanceProbeKey(probeOrigins(p), p.Key))
}

// BalanceFound is the balance query magpie found for p by itself, with its
// field ("" when none was found yet), and whether p is eligible for probing.
func BalanceFound(p Provider) (u, field string, looked bool) {
	p = keyQueryOf(p)
	if !probesBalance(p) {
		return "", "", false
	}
	if u = probedBalanceURL(p); u != "" {
		p.BalanceURL = u
		field = balancePathOf(p)
	}
	return u, field, true
}

// BalanceProbeState says whether magpie looks for p's balance query and
// whether it looked and found none.
func BalanceProbeState(p Provider) (eligible, undetected bool) {
	p = keyQueryOf(p)
	off := p.NoBalanceProbe
	p.NoBalanceProbe = false
	if !probesBalance(p) {
		return false, false
	}
	return true, !off && balanceUndetected(p)
}

func probeBalance(ctx context.Context, p Provider) (string, bool) {
	origins := probeOrigins(p)
	return balance.ProbeBalance(ctx, histDir(), balanceProbeKey(origins, p.Key), origins, func(ctx context.Context, raw string) (bool, int) {
		return askProbe(ctx, p, raw)
	})
}

func askProbe(ctx context.Context, p Provider, raw string) (ok bool, code int) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return false, 0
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
		return false, 0
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return false, res.StatusCode
	}
	q := p
	q.BalanceURL, q.BalancePath = raw, ""
	amount, err := balance.ReadPath(b, balancePathOf(q))
	return err == nil && amount != "", res.StatusCode
}
