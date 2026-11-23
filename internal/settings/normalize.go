package settings

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

func (s Settings) normal() Settings {
	s.Name = CleanName(s.Name)
	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.Lang == "" {
		s.Lang = "system"
	}
	if s.Tray == "" {
		s.Tray = "panel"
	}
	if s.Currency == "provider" {
		// Older settings used a separate currency for totals.
		if s.TotalCurrency == "cny" {
			s.Currency = "cny"
		} else {
			s.Currency = "usd"
		}
	}
	s.TotalCurrency = ""
	if s.Currency == "" {
		s.Currency = "usd"
	}
	if s.CodexWarmup == "off" {
		s.CodexWarmup = ""
	}
	if s.TrayUsageEvery == 0 {
		s.TrayUsageEvery = 3
	}
	if s.UpdateEvery == 0 {
		s.UpdateEvery = 360
	}
	if s.TextSize == 0 {
		s.TextSize = DefaultTextSize()
	}
	// one card, as a magpie before TrayUsages kept it; an empty list
	// sent on purpose (all of them turned off) stays empty
	if s.TrayUsages == nil && s.TrayUsage != "" {
		s.TrayUsages = []string{s.TrayUsage}
	}
	// the times of day: the one a magpie before the lists kept, when the
	// list isn't there (an empty one sent on purpose stays empty), each as
	// 06:00 whichever way it came (6:00, 06:00:00), earliest first, once;
	// and the first kept as the one for that older magpie
	if s.CodexWarmAts == nil && strings.TrimSpace(s.CodexWarmAt) != "" {
		s.CodexWarmAts = []string{s.CodexWarmAt}
	}
	s.CodexWarmAts = clocks(s.CodexWarmAts)
	s.CodexWarmAt = ""
	if len(s.CodexWarmAts) > 0 {
		s.CodexWarmAt = s.CodexWarmAts[0]
	}
	// the check-in's time of day, as 09:00 whichever way it came
	s.CheckinAt = strings.TrimSpace(s.CheckinAt)
	if h, m, ok := Clock(s.CheckinAt); ok {
		s.CheckinAt = fmt.Sprintf("%02d:%02d", h, m)
	}
	s.BarkServer, s.BarkKey, s.BarkDaily = normalBark(s.BarkServer, s.BarkKey, s.BarkDaily)
	// a reply's model name: memberModel, as a magpie before replyModel
	// kept it, when replyModel isn't set, and kept beside it for that
	// magpie
	switch s.ReplyModel {
	case "":
		if s.MemberModel {
			s.ReplyModel = ReplyMember
		}
	case ReplyAsked:
		s.ReplyModel = ""
	}
	s.MemberModel = s.ReplyModel == ReplyMember
	// an account's own, by its name in lower case; one with none follows
	// CodexWarmAt and isn't kept
	if s.CodexWarmAtOf != nil {
		of := map[string]string{}
		for user, at := range s.CodexWarmAtOf {
			user, at = strings.ToLower(strings.TrimSpace(user)), strings.ToLower(strings.TrimSpace(at))
			if h, m, ok := Clock(at); ok {
				at = fmt.Sprintf("%02d:%02d", h, m)
			}
			if user != "" && at != "" {
				of[user] = at
			}
		}
		s.CodexWarmAtOf = of
		if len(of) == 0 {
			s.CodexWarmAtOf = nil
		}
	}
	return s
}

// Clock reads a time of day, "06:00" (seconds, as a time field may send
// them, are dropped), as its hour and minute.
func Clock(at string) (hour, min int, ok bool) {
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, at); err == nil {
			return t.Hour(), t.Minute(), true
		}
	}
	return 0, 0, false
}

// clocks is ats as 06:00 (one Clock can't read kept as it came, for Save
// to name), earliest first, with no empties or repeats; nil when none,
// and an empty list stays one.
func clocks(ats []string) []string {
	if ats == nil {
		return nil
	}
	out := []string{}
	for _, at := range ats {
		at = strings.TrimSpace(at)
		if h, m, ok := Clock(at); ok {
			at = fmt.Sprintf("%02d:%02d", h, m)
		}
		if at != "" && !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	slices.Sort(out)
	return out
}

// ids trims, drops empties and repeats, and keeps the first of each.
func ids(in []string) []string {
	var out []string
	for _, x := range in {
		if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// trayWindows is TrayWindows as kept: each provider's kinds trimmed, once
// each, and a provider with none left out, as it shows every window.
func trayWindows(m map[string][]string) map[string][]string {
	out := map[string][]string{}
	for p, kinds := range m {
		if p, kinds = strings.TrimSpace(p), ids(kinds); p != "" && len(kinds) > 0 {
			out[p] = kinds
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// clientAgents is ClientAgents as kept: the clients' names lower-cased and
// trimmed, an empty name or agent left out.
func clientAgents(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
