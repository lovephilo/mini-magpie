package provider

// The cards another magpie is told (CachedCards) as fresh as this magpie
// knows them, not only as the Usage page last read them (jorben, #1313).
// A magpie that serves only other magpies (`magpie serve` in a container)
// has nobody on its Usage page, so the page's cards were never read
// there, while the same accounts' allowances are read all the time
// behind the requests: the account switching and the Codex warm-up
// (LoginUsage), routing (Allowances, KeyAllowance). Those readings now
// stand on the cards in place of an older one, an account or key with no
// card yet gets one from them, and after a restart, before anything is
// read, the cards are the ones kept on disk (quotas.json, as of when they
// were read). Nothing here asks a vendor.

import (
	"slices"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/plugin"
)

// cardFace is what a card is named and drawn with.
type cardFace struct{ name, icon string }

// accountCard is the face of the card the Usage page gives each account
// of agent, as its usage is read (LoginUsage): a plugin's ("plugin:<id>")
// as the plugin's cards are.
func accountCard(agent string) cardFace {
	if pp, ok := pluginOfAgent(agent); ok && strings.HasPrefix(agent, "plugin:") {
		return pluginCardFace(pp)
	}
	switch agent {
	case "codex":
		return cardFace{"Codex", "codex-color"}
	}
	return cardFace{}
}

// KnownFace is the name and icon magpie knows the provider id by while it
// isn't set up: a built-in subscription signed out of, or with account
// discovery off ("claude" is Claude Code), or a preset's removed since.
// The usage log keeps the id of every provider a call went to, and the
// Usage page names those by this rather than by the bare id (@ByronVon1
// on X: "claude" in the Provider filter). "" for an id magpie doesn't
// know, such as a custom provider removed since.
func KnownFace(id string) (name, icon string) {
	if !strings.HasPrefix(id, "plugin:") {
		if f := accountCard(id); f.name != "" {
			return f.name, f.icon
		}
	}
	if pr := Preset(id); pr != nil {
		return pr.Name, pr.Icon
	}
	return "", ""
}

func pluginCardFace(pp plugin.Provider) cardFace {
	name, icon := pluginCard(pp)
	return cardFace{name, icon}
}

// cardLogins lists the ChatGPT and plugin accounts that can have their own
// Usage card.
func cardLogins() []Login {
	agents := []string{"codex"}
	for _, pp := range plugin.Cached() {
		agents = append(agents, pluginAgent(pp))
	}
	seen := map[string]bool{}
	var out []Login
	for _, agent := range agents {
		ls, _ := usageLogins(agent)
		for _, l := range ls {
			if k := l.Agent + "/" + strings.ToLower(l.User); l.User != "" && !seen[k] {
				seen[k] = true
				out = append(out, l)
			}
		}
	}
	return out
}

// withAccountReadings is cards with each account's latest reading, made
// for the Usage page or behind it (LoginUsage), in place of an older
// one. An account without a card gets one, from its reading, else from
// the one kept on disk (quotas.json) as of when it was made.
func withAccountReadings(cards []SubscriptionQuota) []SubscriptionQuota {
	ls := cardLogins()
	if len(ls) == 0 {
		return cards
	}
	read := map[string]SubscriptionQuota{}
	c := &loginUsageCache
	now := time.Now()
	c.Lock()
	for _, l := range ls {
		k := l.Agent + "/" + strings.ToLower(l.User)
		if e, ok := c.m[k]; ok {
			read[k] = e.asOf(now).read
		}
	}
	c.Unlock()
	out := slices.Clone(cards)
	for _, l := range ls {
		id := loginProvider(l)
		q, ok := read[l.Agent+"/"+strings.ToLower(l.User)]
		i := slices.IndexFunc(out, func(x SubscriptionQuota) bool {
			return x.From == "" && x.Provider == id && strings.EqualFold(x.User, l.User)
		})
		if i >= 0 {
			// the same reading (perLogin's) or a later one
			if ok && q.readSeq >= out[i].readSeq {
				q.Provider, q.Name, q.Icon, q.User = id, out[i].Name, out[i].Icon, out[i].User
				out[i] = q
			}
			continue
		}
		if !ok {
			if q, ok = lastReading(id + "/" + strings.ToLower(l.User)); !ok {
				continue
			}
		}
		f := accountCard(l.Agent)
		q.Provider, q.Name, q.Icon, q.User = id, f.name, f.icon, l.User
		out = append(out, q)
	}
	return out
}

// lastReading is the reading kept on disk under key (keepLast), with its
// date (AsOf).
func lastReading(key string) (SubscriptionQuota, bool) {
	c := &lastQuotas
	c.Lock()
	defer c.Unlock()
	c.load()
	return c.reading(key)
}

// cardKey identifies the key and display name used for its balance card.
type cardKey struct {
	user string
	key  string
}

// cardKeys are the keys p's plan and balance cards are read with, in the
// order requests try them: the key in use first, then each other one on.
// One entry per key, even two of one name: each card is read and kept by
// its key (keyTag), and a map by the name made the second of one name
// drop out — one card told another magpie where the Usage page has two.
func cardKeys(p Provider) []cardKey {
	others := 0
	for _, k := range p.Keys {
		if !k.Off && k.Key != "" && k.Key != p.Key {
			others++
		}
	}
	name := func(n, key string) string {
		if n == "" {
			return Mask(key)
		}
		return n
	}
	first := cardKey{key: p.Key}
	if others > 0 {
		first.user = name(p.KeyName, p.Key)
	}
	out := []cardKey{first}
	for _, k := range p.Keys {
		if !k.Off && k.Key != "" && k.Key != p.Key {
			out = append(out, cardKey{user: name(k.Name, k.Key), key: k.Key})
		}
	}
	return out
}

// keyCardProviders lists providers whose keys can have a balance card.
func keyCardProviders() []Provider {
	var out []Provider
	for _, p := range All() {
		if !p.Hidden && !p.Off && p.Account == nil && p.Key != "" {
			out = append(out, p)
		}
	}
	return out
}

// keptKeyBalances loads the last saved readings before a refresh.
func keptKeyBalances(ps []Provider) []SubscriptionQuota {
	balances := []SubscriptionQuota{}
	for _, p := range ps {
		for _, ck := range cardKeys(p) {
			q, ok := lastReading(p.ID + "/" + keyTag("balance", ck.key))
			if !ok || !strings.EqualFold(q.User, ck.user) {
				continue
			}
			q.Provider, q.Name, q.Icon = p.ID, p.Name, p.Icon
			balances = append(balances, q)
		}
	}
	return balances
}

// withKeyReadings overlays the most recent routing readings on the balance cards.
func withKeyReadings(cards []SubscriptionQuota, ps []Provider) []SubscriptionQuota {
	out := slices.Clone(cards)
	for _, p := range ps {
		// Match each key once, even when several keys share a name.

		claimed := map[int]bool{}
		for _, ck := range cardKeys(p) {
			i := -1
			for j, q := range out {
				if !claimed[j] && q.From == "" && q.Provider == p.ID && strings.EqualFold(q.User, ck.user) {
					i = j
					break
				}
			}
			if i >= 0 {
				claimed[i] = true
			}
			r := keyRead(p.ID + "#" + keyID(ck.key))
			if r.seq == 0 {
				continue
			}
			var q SubscriptionQuota
			switch {
			case i >= 0 && r.seq <= out[i].readSeq:
				continue // the card was read since
			case i >= 0:
				q = out[i]
			case len(r.ws) == 0 && r.balance == "":
				continue // a key without a plan, nor a balance read
			default:
				q = SubscriptionQuota{Provider: p.ID, Name: p.Name, Icon: p.Icon, User: ck.user}
			}
			at := r.at
			q.Windows, q.ReadAt, q.AsOf, q.Error, q.readSeq = slices.Clone(r.ws), &at, nil, "", r.seq
			if q.Windows == nil {
				q.Windows = []QuotaWindow{}
			}
			if r.balance != "" {
				q.Balance, q.BalanceParts = r.balance, r.parts
			}
			if i >= 0 {
				out[i] = q
			} else {
				claimed[len(out)] = true
				out = append(out, q)
			}
		}
	}
	return out
}

// keyRead is what routing last read of the key id (provider id#key id).
func keyRead(id string) keyReading {
	c := &keyAllowances
	c.Lock()
	defer c.Unlock()
	if e := c.m[id]; e != nil {
		return e.read
	}
	return keyReading{}
}

// keyReading is a key's windows as routing read them, with the plan or
// balance read with them, for its card.
type keyReading struct {
	ws      []QuotaWindow
	balance string
	parts   []BalancePart
	at      time.Time
	seq     uint64 // quotaReading's, begun as it was asked
}
