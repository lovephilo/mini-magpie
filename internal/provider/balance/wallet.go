package balance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// WalletSpend tracks one wallet window's cumulative spend within its period.
type WalletSpend struct {
	Ends  time.Time `json:"ends"`
	Since time.Time `json:"since"`
	Spent float64   `json:"spent"`
	Last  float64   `json:"last"`
}

var walletSpends struct {
	sync.Mutex
	m    map[string]WalletSpend
	path string
}

// WalletSpendPath returns the wallet-spend.json path inside dir.
func WalletSpendPath(dir string) string {
	return filepath.Join(dir, "wallet-spend.json")
}

// ResetWalletSpends clears the cached in-memory wallet spend table (used by
// tests after rewriting wallet-spend.json).
func ResetWalletSpends() {
	walletSpends.Lock()
	walletSpends.path = ""
	walletSpends.Unlock()
}

// WalletPeriodEnd returns when the spend period starting at now ends: the
// window's reset when known, otherwise next local midnight.
func WalletPeriodEnd(resetsAt *time.Time, resetSecs int64, now time.Time) time.Time {
	switch {
	case resetsAt != nil && resetsAt.After(now):
		return *resetsAt
	case resetSecs > 0:
		return now.Add(time.Duration(resetSecs) * time.Second)
	}
	y, m, d := now.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
}

// NoteWalletSpend records a fresh wallet balance reading under key in
// dir/wallet-spend.json and returns the period's running spend.
func NoteWalletSpend(dir, key string, bal float64, resetsAt *time.Time, resetSecs int64, now time.Time) WalletSpend {
	path := WalletSpendPath(dir)
	c := &walletSpends
	c.Lock()
	defer c.Unlock()
	if c.path != path {
		c.path, c.m = path, nil
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &c.m)
		}
	}
	s, ok := c.m[key]
	switch {
	case !ok || !now.Before(s.Ends) || now.Before(s.Since):
		s = WalletSpend{Ends: WalletPeriodEnd(resetsAt, resetSecs, now), Since: now, Last: bal}
	case bal < s.Last:
		s.Spent += s.Last - bal
		s.Last = bal
	case bal > s.Last:
		s.Last = bal
	default:
		return s
	}
	if c.m == nil {
		c.m = map[string]WalletSpend{}
	}
	c.m[key] = s
	for k, e := range c.m {
		if now.Sub(e.Ends) > 7*24*time.Hour {
			delete(c.m, k)
		}
	}
	if raw, err := json.Marshal(c.m); err == nil {
		_ = writeFileAtomic(path, raw)
	}
	return s
}
