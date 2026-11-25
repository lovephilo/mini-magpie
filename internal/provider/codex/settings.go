package codex

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// AutoReview is the OpenAI reviewer model that Codex asks its auto-review of
// an approval (the guardian) on.
const AutoReview = "codex-auto-review"

// ChatGPTReviewFree reports whether a call on model by a ChatGPT account on
// plan is free (counted in none of its usage windows and charged nothing).
func ChatGPTReviewFree(model, plan string) bool {
	return strings.EqualFold(strings.TrimSpace(model), AutoReview) && !strings.EqualFold(strings.TrimSpace(plan), "free")
}

// ServiceTier returns the validated Codex service tier from settings s.
func ServiceTier(s settings.Settings) string {
	v := strings.TrimSpace(s.CodexServiceTier)
	if !slices.Contains(settings.CodexServiceTiers, v) {
		return ""
	}
	return v
}

// SetServiceTier validates and persists settings.CodexServiceTier.
func SetServiceTier(tier string) error {
	tier = strings.TrimSpace(tier)
	if !slices.Contains(settings.CodexServiceTiers, tier) {
		return fmt.Errorf("Codex's service tier must be one of %q, not %q", settings.CodexServiceTiers[1:], tier)
	}
	s := settings.Load()
	if s.CodexServiceTier == tier {
		return nil
	}
	s.CodexServiceTier = tier
	return settings.Save(s)
}

// SetOpen validates and persists settings.CodexOpen ("", "app", or "terminal").
func SetOpen(v string) error {
	v = strings.TrimSpace(v)
	if !slices.Contains(settings.CodexOpens, v) {
		return fmt.Errorf("Open Codex with must be one of %q, not %q", settings.CodexOpens[1:], v)
	}
	s := settings.Load()
	if s.CodexOpen == v {
		return nil
	}
	s.CodexOpen = v
	return settings.Save(s)
}

// Client returns the validated Codex client identifier from settings s.
func Client(s settings.Settings) string {
	v := strings.TrimSpace(s.CodexClient)
	if !slices.Contains(settings.CodexClients, v) {
		return ""
	}
	return v
}

// SetClient validates and persists settings.CodexClient.
func SetClient(v string) error {
	v = strings.TrimSpace(v)
	if !slices.Contains(settings.CodexClients, v) {
		return fmt.Errorf("the Codex client must be one of %q, not %q", settings.CodexClients[1:], v)
	}
	s := settings.Load()
	if s.CodexClient == v {
		return nil
	}
	s.CodexClient = v
	return settings.Save(s)
}

// CompactModel returns the configured compaction model from s, rewritten via
// renameRef if non-nil.
func CompactModel(s settings.Settings, renameRef func(string) string) string {
	id := strings.TrimSpace(s.CodexCompactModel)
	if id == "" {
		return ""
	}
	if renameRef != nil {
		return renameRef(id)
	}
	return id
}

// SetCompactModel validates and persists settings.CodexCompactModel, calling
// onChanged when saved.
func SetCompactModel(id string, onChanged func()) error {
	id = strings.TrimSpace(id)
	if pid, model, ok := strings.Cut(id, "/"); id != "" && (!ok || pid == "" || model == "") {
		return fmt.Errorf("Codex's compaction can't be put on %q: pick one of magpie's models (provider/model)", id)
	}
	s := settings.Load()
	if s.CodexCompactModel == id {
		return nil
	}
	s.CodexCompactModel = id
	if err := settings.Save(s); err != nil {
		return err
	}
	if onChanged != nil {
		onChanged()
	}
	return nil
}

// SuggestionsModel returns the configured prompt-suggestions model from s,
// rewritten via renameRef if non-nil.
func SuggestionsModel(s settings.Settings, renameRef func(string) string) string {
	id := strings.TrimSpace(s.CodexSuggestions)
	if id == "" {
		return ""
	}
	if renameRef != nil {
		return renameRef(id)
	}
	return id
}

// SetSuggestionsModel validates and persists settings.CodexSuggestions, calling
// onChanged when saved.
func SetSuggestionsModel(id string, onChanged func()) error {
	id = strings.TrimSpace(id)
	if pid, model, ok := strings.Cut(id, "/"); id != "" && (!ok || pid == "" || model == "") {
		return fmt.Errorf("Codex's prompt suggestions can't be put on %q: pick one of magpie's models (provider/model)", id)
	}
	s := settings.Load()
	if s.CodexSuggestions == id {
		return nil
	}
	s.CodexSuggestions = id
	if err := settings.Save(s); err != nil {
		return err
	}
	if onChanged != nil {
		onChanged()
	}
	return nil
}

// Ways a Codex account spends its credits, for SetCreditsMode.
const (
	CreditsOn    = "on"
	CreditsFirst = "first"
	CreditsLast  = "last"
	CreditsOff   = "off"
)

// UsesCredits reports whether the Codex account user spends credits past a
// used-up usage window.
func UsesCredits(user string) bool {
	return !slices.Contains(settings.Load().CodexNoCredits, accountKey(user))
}

// UsesCreditsLast reports whether user spends credits only after all non-credit
// alternatives.
func UsesCreditsLast(user string) bool {
	user = accountKey(user)
	s := settings.Load()
	return user != "" && slices.Contains(s.CodexCreditsLast, user) && !slices.Contains(s.CodexNoCredits, user)
}

// UsesCreditsFirst reports whether user spends credits before moving to another
// account.
func UsesCreditsFirst(user string) bool {
	user = accountKey(user)
	s := settings.Load()
	return user != "" && slices.Contains(s.CodexCreditsFirst, user) && !slices.Contains(s.CodexNoCredits, user) && !slices.Contains(s.CodexCreditsLast, user)
}

// SetCredits turns credit spending on or off for user.
func SetCredits(user string, on bool) error {
	if on {
		return SetCreditsMode(user, CreditsOn)
	}
	return SetCreditsMode(user, CreditsOff)
}

// CreditsMode returns how user spends credits: CreditsOn, CreditsFirst,
// CreditsLast, or CreditsOff.
func CreditsMode(user string) string {
	switch {
	case !UsesCredits(user):
		return CreditsOff
	case UsesCreditsLast(user):
		return CreditsLast
	case UsesCreditsFirst(user):
		return CreditsFirst
	}
	return CreditsOn
}

// SetCreditsMode updates how user spends credits.
func SetCreditsMode(user, mode string) error {
	if mode != CreditsOn && mode != CreditsFirst && mode != CreditsLast && mode != CreditsOff {
		return fmt.Errorf("credits: %q is not on, first, last or off", mode)
	}
	user = accountKey(user)
	s := settings.Load()
	not := func(u string) bool { return u == user }
	s.CodexNoCredits = slices.DeleteFunc(s.CodexNoCredits, not)
	s.CodexCreditsLast = slices.DeleteFunc(s.CodexCreditsLast, not)
	s.CodexCreditsFirst = slices.DeleteFunc(s.CodexCreditsFirst, not)
	if user != "" {
		switch mode {
		case CreditsOff:
			s.CodexNoCredits = append(s.CodexNoCredits, user)
		case CreditsFirst:
			s.CodexCreditsFirst = append(s.CodexCreditsFirst, user)
		case CreditsLast:
			s.CodexCreditsLast = append(s.CodexCreditsLast, user)
		}
	}
	return settings.Save(s)
}

// GoesOnCredits reports whether a ChatGPT account continues past its window
// allowance on credits.
func GoesOnCredits(has, unlimited bool, balance string) bool {
	if unlimited {
		return true
	}
	if !has {
		return false
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(balance), 64)
	return err != nil || n > 0
}
