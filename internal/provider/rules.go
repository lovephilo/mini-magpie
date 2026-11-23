package provider

import (
	"slices"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/rules"
)

// Package bridge to internal/provider/rules preserving the public provider
// rule API and hosting the Group/Member/Entry-specific rule evaluators.
type (
	Rule        = rules.Rule
	TimeWindow  = rules.TimeWindow
	Cond        = rules.Cond
	RuleRequest = rules.RuleRequest
	Paused      = rules.Paused
)

const (
	MaxIntent       = rules.MaxIntent
	MaxCondText     = rules.MaxCondText
	UnknownRuleWord = rules.UnknownRuleWord
)

var (
	Efforts    = rules.Efforts
	Weekdays   = rules.Weekdays
	CondFields = rules.CondFields
	CondOps    = rules.CondOps
)

func ValidZone(name string) bool                    { return rules.ValidZone(name) }
func LocalZone() string                             { return rules.LocalZone() }
func ParseDay(s string) (string, bool)              { return rules.ParseDay(s) }
func ParseTokens(v string) (int, error)             { return rules.ParseTokens(v) }
func ParseDays(v string) ([]string, error)          { return rules.ParseDays(v) }
func ParseTimeWindow(v string) (*TimeWindow, error) { return rules.ParseTimeWindow(v) }
func ParseCond(s string) (Cond, error)              { return rules.ParseCond(s) }
func RuleWords(line string) []string                { return rules.RuleWords(line) }
func FolderUnder(folder, root string) bool          { return rules.FolderUnder(folder, root) }
func RulesRead(rs []Rule, field string) bool        { return rules.RulesRead(rs, field) }
func MatchRule(rs []Rule, q RuleRequest) int        { return rules.MatchRule(rs, q) }
func ThenUses(rs []Rule, q RuleRequest, n int, uses []string) []string {
	return rules.ThenUses(rs, q, n, uses)
}
func Intents(rs []Rule, q RuleRequest) []string              { return rules.Intents(rs, q) }
func cleanRules(rs []Rule, members []string) ([]Rule, error) { return rules.Clean(rs, members) }

func ruleTarget(g Group) rules.Target {
	return rules.Target{
		ID:         g.ID,
		Members:    g.Members,
		Classifier: g.Classifier,
		PlainModel: func(m string) string { model, _ := MemberEffort(m); return model },
	}
}

// ParseRule makes a rule of k=v words; the model is resolved among the
// group's members. classifier is the group's classifier when one was
// given, at the place asked for (from 1) when one was.
func ParseRule(g Group, words []string) (r Rule, at int, classifier string, err error) {
	return rules.ParseRule(ruleTarget(g), words)
}

// GroupMember is the group's member a typed model names: its id, its
// model id without the provider, or the model's last name — each with the
// effort fixed on the member ("m:high") or, when only one member is of
// that model, without it.
func GroupMember(g Group, in string) (string, error) {
	return rules.ResolveMember(ruleTarget(g), in)
}

// ruledEntry tells agents what a group with rules can do: images, when a
// rule of images alone sends every request with one to a member that takes
// them (and any rule before it, which may take such a request first, sends
// to one that does too); and a longer context, when a rule sends every
// request past a length the other members can all take to one with more
// room. Without rules the group can do what all its members can — but for
// its context, which groupEntries already takes from its largest member
// (#712), so a rule of length never lifts it there.
func ruledEntry(e *Entry, g Group, ms []Member, entries []Entry) {
	// of is what a member takes: a group in the group takes what every
	// one of its models does
	of := func(id string) (Entry, bool) {
		var out Entry
		found := false
		for _, m := range ms {
			if m.ID != id && !slices.ContainsFunc(m.Also, func(o Member) bool { return o.ID == id }) {
				continue // one of a later group in the group too (#2361)
			}
			for _, x := range entries {
				if x.Provider.ID != m.Provider.ID || x.Model != m.Model {
					continue
				}
				if !found {
					out, found = x, true
					break
				}
				if x.Context > 0 && (out.Context == 0 || x.Context < out.Context) {
					out.Context = x.Context
				}
				out.Images = out.Images && x.Images
				out.ImageInput = sharedImageInput(out.ImageInput, x.ImageInput)
				break
			}
		}
		return out, found
	}
	// ofRule is what every member a rule sends to takes: a request it
	// matches may go to any of them
	ofRule := func(r Rule) (Entry, bool) {
		var out Entry
		for i, id := range r.Uses() {
			x, ok := of(id)
			if !ok {
				return Entry{}, false
			}
			if i == 0 {
				out = x
				continue
			}
			if x.Context > 0 && (out.Context == 0 || x.Context < out.Context) {
				out.Context = x.Context
			}
			out.Images = out.Images && x.Images
			out.ImageInput = sharedImageInput(out.ImageInput, x.ImageInput)
		}
		return out, r.Use != ""
	}
	sees := func(x Entry) bool { return x.Images && (x.ImageInput == nil || *x.ImageInput) }
	for i, r := range g.Rules {
		x, ok := ofRule(r)
		if !ok || r.Pause {
			continue
		}
		if r.Images && r.Tokens == 0 && r.Effort == "" && len(r.Agents) == 0 && len(r.Where) == 0 && r.Intent == "" && !r.Compact && r.Time == nil && !r.ByFolder() && sees(x) && !e.Images &&
			!slices.ContainsFunc(g.Rules[:i], func(b Rule) bool { y, ok := ofRule(b); return !b.Pause && (!ok || !sees(y)) }) {
			e.Images, e.ImageInput = true, x.ImageInput
		}
		if r.Tokens == 0 || r.Images || r.Effort != "" || len(r.Agents) > 0 || len(r.Where) > 0 || r.Intent != "" || r.Compact || r.Time != nil || r.ByFolder() || x.Context <= e.Context {
			continue // only a rule of length alone takes every long request
		}
		// every request up to the rule's length must fit whoever may get
		// it, and a longer one may still be taken by a rule before
		fits := x.Context
		for _, m := range ms {
			if r.Names(m.ID) {
				continue
			}
			if y, ok := of(m.ID); ok && y.Context > 0 && y.Context < r.Tokens {
				fits = 0 // a request shorter than the rule's length may not fit it
			}
		}
		for _, before := range g.Rules[:i] {
			// one not ready now leaves what it matches to the group's order
			if before.Pause {
				continue
			}
			if y, ok := ofRule(before); !ok {
				fits = 0
			} else if y.Context < fits {
				fits = y.Context
			}
		}
		if fits > e.Context {
			e.Context = fits
		}
	}
}

// PausesByFolder reports whether a pause rule of g, or of a group in it on
// the way to one of ms, holds by folder: the request's folder is then
// read before the pauses are looked at.
func PausesByFolder(g Group, ms []Member) bool {
	byFolder := func(x Group) bool {
		return slices.ContainsFunc(x.Rules, func(r Rule) bool { return r.Pause && r.ByFolder() })
	}
	return byFolder(g) || slices.ContainsFunc(ms, func(m Member) bool { return slices.ContainsFunc(m.Via, byFolder) })
}

// PausedOut leaves out of ms the models a pause rule holds for now, for a
// request from agent working in folder ("" when it didn't say, or wasn't
// read: see PausesByFolder): the group's own, or those of a group in it on
// the way to them. A rule naming a group in the group pauses every model
// of it.
func PausedOut(g Group, ms []Member, agent, folder string, at time.Time) (kept []Member, paused []Paused) {
	if !slices.ContainsFunc(g.Rules, func(r Rule) bool { return r.Pause }) &&
		!slices.ContainsFunc(ms, func(m Member) bool {
			return slices.ContainsFunc(m.Via, func(v Group) bool { return slices.ContainsFunc(v.Rules, func(r Rule) bool { return r.Pause }) })
		}) {
		return ms, nil
	}
	for _, m := range ms {
		var hit *Paused
		for d := 0; d <= len(m.Via) && hit == nil; d++ {
			by, in := g, ""
			if d > 0 {
				by, in = m.Via[d-1], m.Via[d-1].ID
			}
			for i, r := range by.Rules {
				if d < len(m.Path) && pathNames(m.Path[d:], r.Use) && r.Pauses(agent, folder, at) {
					hit = &Paused{Member: m.Spelled(), Group: in, Rule: i + 1, Use: r.Use, When: r.Conditions(), ByFolder: r.ByFolder()}
					if r.ByFolder() {
						hit.Folder = folder
					}
					break
				}
			}
		}
		if hit != nil {
			paused = append(paused, *hit)
			continue
		}
		kept = append(kept, m)
	}
	return kept, paused
}

// pathNames reports whether a member's way down from a group (its id
// there first, its model last) is what that group's rule names: the
// member itself, or the model when a group in the group, ahead of it, has
// it too (#625).
func pathNames(path []string, id string) bool {
	return path[0] == id || !strings.HasPrefix(id, GroupPrefix) && len(path) > 1 && path[len(path)-1] == id
}
