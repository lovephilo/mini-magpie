package provider

// Package bridge to internal/provider/balance plus Provider-level balance HTTP
// queries and KeyBalances caching.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/balance"
)

type BalancePart = balance.Part

const (
	newAPIKeyUsage  = balance.NewAPIKeyUsage
	newAPIUserSelf  = balance.NewAPIUserSelf
	newAPIQuotaPath = balance.NewAPIQuotaPath
	newAPIKeyPath   = balance.NewAPIKeyPath
	creditGrants    = balance.CreditGrants
	sub2APIProfile  = balance.Sub2APIProfile
	sub2APIKeyUsage = balance.Sub2APIKeyUsage

	SplitGranted = balance.SplitGranted
	SplitTopUp   = balance.SplitTopUp
)

var errNoBalance = balance.ErrNoBalance

// SplitWords is a balance's split on one line, in English, for the TUI and CLI.
func SplitWords(split []BalancePart) string { return balance.SplitWords(split) }

// TakesBalanceToken reports whether the configured query accepts an account token.
func TakesBalanceToken(p Provider) bool { return p.BalanceURL != "" }

func balancePathOf(p Provider) string {
	p = keyQueryOf(p)
	return balance.DefaultPathForURL(p.BalanceURL, p.BalancePath)
}

func keyQueryOf(p Provider) Provider {
	p.BalanceURL, p.BalancePath, p.BalanceToken = balance.RewriteTokenQuery(
		p.BalanceURL, p.BalancePath, p.BalanceToken, p.Key, p.Headers,
	)
	return p
}

// BalanceQuery is the Balance URL and field the provider's balance is asked at,
// which differ from the saved ones for an account query left without its token.
func BalanceQuery(p Provider) (balanceURL, field string) {
	p = keyQueryOf(p)
	if u := probedBalanceURL(p); u != "" {
		p.BalanceURL = u
		return u, balancePathOf(p)
	}
	return p.BalanceURL, p.BalancePath
}

func balanceURLPath(raw string) string            { return balance.URLPath(raw) }
func balanceRefusal(b []byte) (string, bool)      { return balance.Refusal(b) }
func newAPIUserHint(msg string) string            { return balance.NewAPIUserHint(msg) }
func money(sign string, v float64) string         { return balance.Money(sign, v) }
func number(v any) (float64, bool)                { return balance.Number(v) }
func joinBalanceParts(parts []BalancePart) string { return balance.JoinParts(parts) }
func readBalancePath(b []byte, path string) (string, error) {
	return balance.ReadPath(b, path)
}
func readBalanceParts(b []byte, path string) ([]BalancePart, error) {
	return balance.ReadParts(b, path)
}
func balanceMethodOf(m string) (string, error)        { return balance.MethodOf(m) }
func withBalanceKey(s, key string, inURL bool) string { return balance.WithKey(s, key, inURL) }
func cardParts(parts []BalancePart) []BalancePart     { return balance.CardParts(parts) }
func balanceAuthorization(token string) string        { return balance.Authorization(token) }

func sub2APIKeyLimits(p Provider) bool {
	p = keyQueryOf(p)
	return p.BalanceURL != "" && balance.URLPath(p.BalanceURL) == sub2APIKeyUsage
}

func hasBalanceSource(p Provider) bool {
	return keyQueryOf(p).BalanceURL != ""
}

func balanceAccountWide(p Provider, body []byte) bool {
	if p.BalanceToken != "" {
		return true
	}
	if !sub2APIKeyLimits(p) {
		return false
	}
	return balance.IsUnrestricted(body)
}

// Balance asks the vendor what is left on the provider's key in use. ok is
// false when there is no way to ask it.
func Balance(ctx context.Context, p Provider) (amount string, ok bool, err error) {
	amount, _, ws, _, ok, err := balanceRead(ctx, p)
	if !ok && errors.Is(err, errNoBalance) {
		return "", false, nil
	}
	if err == nil && amount == "" && len(ws) > 0 {
		left := ws[0].Limit - ws[0].Amount
		for _, w := range ws[1:] {
			left = min(left, w.Limit-w.Amount)
		}
		amount = money("$", max(0, left))
	}
	return amount, ok, err
}

func balanceRead(ctx context.Context, p Provider) (amount string, parts []BalancePart, ws []QuotaWindow, wide, ok bool, err error) {
	ctx = p.Via(ctx)
	p = keyQueryOf(p)
	p.Headers = userIDHeader(p.Headers)
	if p.BalanceURL == "" && probesBalance(p) {
		u, found := probeBalance(ctx, p)
		if !found {
			return "", nil, nil, false, false, errNoBalance
		}
		p.BalanceURL = u
	}
	if p.BalanceURL == "" || p.Account != nil || p.Key == "" {
		return "", nil, nil, false, false, nil
	}
	if p.BalanceToken != "" {
		switch balance.URLPath(p.BalanceURL) {
		case newAPIKeyUsage:
			return "", nil, nil, false, true, balance.ErrKeyUsageWithToken(p.BalanceURL)
		case sub2APIKeyUsage:
			return "", nil, nil, false, true, balance.ErrSub2APIKeyUsageWithToken(p.BalanceURL)
		}
	}
	method, err := balance.MethodOf(p.BalanceMethod)
	if err != nil {
		return "", nil, nil, false, true, err
	}
	req, err := http.NewRequestWithContext(ctx, method, balance.WithKey(p.BalanceURL, p.Key, true), nil)
	if err != nil {
		return "", nil, nil, false, true, err
	}
	if p.BalanceToken == "" {
		for k, v := range AuthHeaders(p, Chat) {
			req.Header.Set(k, v)
		}
	}
	for k, v := range p.SentHeaders(ctx) {
		req.Header.Set(k, balance.WithKey(v, p.Key, false))
	}
	if p.BalanceToken != "" {
		req.Header.Set("Authorization", balance.Authorization(p.BalanceToken))
	}
	req.Header.Set("Accept", "application/json")
	res, err := Keyed(http.DefaultClient).Do(req)
	if err != nil {
		if k := url.QueryEscape(p.Key); k != "" && strings.Contains(err.Error(), k) {
			return "", nil, nil, false, true, errors.New(strings.ReplaceAll(err.Error(), k, Mask(p.Key)))
		}
		return "", nil, nil, false, true, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if msg, refused := balance.Refusal(b); refused {
		msg = balance.NewAPIUserHint(msg)
		if res.StatusCode >= 300 {
			msg = res.Status + ": " + msg
		}
		return "", nil, nil, false, true, errors.New(msg)
	}
	if res.StatusCode >= 300 {
		msg := strings.Join(strings.Fields(string(b)), " ")
		if !strings.HasPrefix(msg, "{") {
			return "", nil, nil, false, true, errors.New(res.Status)
		}
		if r := []rune(msg); len(r) > 200 {
			msg = string(r[:200]) + "…"
		}
		return "", nil, nil, false, true, fmt.Errorf("%s: %s", res.Status, msg)
	}
	if sub2APIKeyLimits(p) {
		ws, _ = readSub2APIKeyLimits(b)
	}
	parts, err = balance.ReadParts(b, balancePathOf(p))
	if err != nil {
		if len(ws) > 0 && strings.TrimSpace(p.BalancePath) == "" {
			return "", nil, ws, false, true, nil
		}
		return "", nil, nil, false, true, err
	}
	return balance.JoinParts(parts), parts, ws, balanceAccountWide(p, b), true, nil
}

var keyBalanceCache struct {
	sync.Mutex
	at   time.Time
	data []SubscriptionQuota
}

// ForgetBalances has the next KeyBalances ask again, after a provider's key or
// balance token changed.
func ForgetBalances() {
	keyBalanceCache.Lock()
	keyBalanceCache.data = nil
	keyBalanceCache.Unlock()
	forgetKeyAllowances()
}

// KeyBalances is the balance of every provider magpie can ask one of, the key
// in use and each other key it has on — or its account's, once, when it has a
// token for that — as cards beside the subscriptions' allowances.
func KeyBalances(ctx context.Context) []SubscriptionQuota {
	c := &keyBalanceCache
	_, again := refreshing(ctx)
	c.Lock()
	if !again && c.data != nil && (time.Since(c.at) < time.Minute || heldRead(ctx)) {
		defer c.Unlock()
		return c.data
	}
	kept := c.data
	c.Unlock()
	ctx, seq := quotaReading(ctx)
	type job struct {
		p    Provider
		user string
		own  bool
	}
	var jobs []job
	for _, p := range All() {
		if p.Hidden || p.Off || p.Account != nil || p.Key == "" {
			continue
		}
		query := keyQueryOf(p)
		hasQuery := query.BalanceURL != ""
		if !hasQuery && !probesBalance(p) {
			if p.TakesOwnBalance() {
				for _, k := range ownBalanceKeys(p) {
					jobs = append(jobs, job{k.p, k.user, true})
				}
			}
			continue
		}
		others := 0
		if hasQuery && query.BalanceToken != "" {
			jobs = append(jobs, job{p, "", false})
			continue
		}
		for _, k := range p.Keys {
			if !k.Off && k.Key != "" && k.Key != p.Key {
				others++
			}
		}
		if others == 0 {
			jobs = append(jobs, job{p, "", false})
			continue
		}
		first := p.KeyName
		if first == "" {
			first = Mask(p.Key)
		}
		jobs = append(jobs, job{p, first, false})
		for _, k := range p.Keys {
			if k.Off || k.Key == "" || k.Key == p.Key {
				continue
			}
			q := p
			q.Key = k.Key
			name := k.Name
			if name == "" {
				name = Mask(k.Key)
			}
			jobs = append(jobs, job{q, name, false})
		}
	}
	jobs = slices.DeleteFunc(jobs, func(j job) bool {
		return !wantsCard(ctx, j.p.ID, j.user) && !sharesAskedCard(ctx, kept, j.p.ID, j.user)
	})
	out := make([]SubscriptionQuota, len(jobs))
	var wg sync.WaitGroup
	var slots keySlots
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer slots.take(ctx, j.p.ID)()
			if j.own {
				out[i], _ = ownBalanceCard(j.p, j.p.Key, j.user)
				return
			}
			q := SubscriptionQuota{Provider: j.p.ID, Name: j.p.Name, Icon: j.p.Icon, User: j.user, Windows: []QuotaWindow{}}
			amount, parts, ws, wide, _, err := balanceRead(ctx, j.p)
			if errors.Is(err, errNoBalance) {
				if j.p.TakesOwnBalance() {
					out[i], _ = ownBalanceCard(j.p, j.p.Key, j.user)
				}
				return
			}
			if err != nil {
				q.Error = err.Error()
			} else {
				q.Balance = amount
				q.BalanceParts = balance.CardParts(parts)
				q.Windows = append(q.Windows, ws...)
				q.wideBalance = wide
				now := time.Now()
				q.ReadAt = &now
				noteKeyAllowance(j.p, ws, now)
			}
			out[i] = keepReading(ctx, q, keyTag("balance", j.p.Key))
		}()
	}
	wg.Wait()
	out = slices.DeleteFunc(out, func(q SubscriptionQuota) bool { return q.Provider == "" })
	if ctx.Err() == nil {
		noteBalanceHistory(out, time.Now())
		h := sharedBalanceHist(slices.Concat(kept, out))
		c.Lock()
		c.data = shareBalances(cacheCards(c.data, out, seq, again), h)
		if !again {
			c.at, out = time.Now(), c.data
		} else {
			for i := range out {
				for _, k := range c.data {
					if k.Provider == out[i].Provider && strings.EqualFold(k.User, out[i].User) {
						out[i].SharedBalance = k.SharedBalance
					}
				}
			}
		}
		c.Unlock()
	}
	return out
}
