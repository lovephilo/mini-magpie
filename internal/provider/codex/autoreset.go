package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Auto-reset trigger cases.
const (
	ResetCaseWeek     = "week"
	ResetCaseExpiring = "expiring"

	// AutoResetAny stands for every account in Spent when persisted state could
	// not be read; AutoResetWeek is the longest a weekly spend counts for.
	AutoResetAny  = "*"
	AutoResetWeek = 7 * 24 * time.Hour
)

// Window is the minimal usage window projection needed by Codex auto-reset and
// expiring-reset policies without coupling codex to parent quota types.
type Window struct {
	Used     float64
	Span     time.Duration
	Aside    bool
	ResetsAt *time.Time
}

// AutoResetWhen returns whether user auto-spends resets on weekly exhaustion
// and/or before expiry.
func AutoResetWhen(user string) (week, expiring bool) {
	user = strings.ToLower(user)
	s := settings.Load()
	if user == "" || !slices.Contains(s.CodexAutoReset, user) {
		return false, false
	}
	switch s.CodexAutoResetOnly[user] {
	case ResetCaseWeek:
		return true, false
	case ResetCaseExpiring:
		return false, true
	}
	return true, true
}

// AutoResetEnabled reports whether user auto-spends resets under either trigger.
func AutoResetEnabled(user string) bool {
	week, expiring := AutoResetWhen(user)
	return week || expiring
}

// AutoResetsEnabled reports whether agent's account user auto-spends resets.
func AutoResetsEnabled(agent, user string) bool {
	return agent == "codex" && AutoResetEnabled(user)
}

// AutoResetsWeek reports whether agent's account user auto-spends on weekly exhaustion.
func AutoResetsWeek(agent, user string) bool {
	week, _ := AutoResetWhen(user)
	return agent == "codex" && week
}

// AutoResetsExpiring reports whether agent's account user auto-spends before expiry.
func AutoResetsExpiring(agent, user string) bool {
	_, expiring := AutoResetWhen(user)
	return agent == "codex" && expiring
}

// AutoResetWords returns a brief English summary of user's auto-reset policy.
func AutoResetWords(user string) string {
	switch week, expiring := AutoResetWhen(user); {
	case week && expiring:
		return "auto"
	case week:
		return "auto when the week runs out"
	case expiring:
		return "auto before one expires"
	}
	return ""
}

// SetAutoReset enables or disables both auto-reset triggers for user.
func SetAutoReset(user string, on bool) error {
	return setAutoReset(user, on, on)
}

// SetAutoResetCase toggles one auto-reset trigger while preserving the other.
func SetAutoResetCase(user, when string, on bool) error {
	week, expiring := AutoResetWhen(strings.TrimSpace(user))
	switch when {
	case ResetCaseWeek:
		week = on
	case ResetCaseExpiring:
		expiring = on
	default:
		return fmt.Errorf("a reset is used by itself when the week runs out (%s) or before one expires (%s), not %q", ResetCaseWeek, ResetCaseExpiring, when)
	}
	return setAutoReset(user, week, expiring)
}

func setAutoReset(user string, week, expiring bool) error {
	user = strings.ToLower(strings.TrimSpace(user))
	s := settings.Load()
	s.CodexAutoReset = slices.DeleteFunc(slices.Clone(s.CodexAutoReset), func(u string) bool { return u == user })
	only := map[string]string{}
	for u, c := range s.CodexAutoResetOnly {
		if u != user {
			only[u] = c
		}
	}
	if user != "" && (week || expiring) {
		s.CodexAutoReset = append(s.CodexAutoReset, user)
		switch {
		case !expiring:
			only[user] = ResetCaseWeek
		case !week:
			only[user] = ResetCaseExpiring
		}
	}
	s.CodexAutoResetOnly = only
	return settings.Save(s)
}

// SetResetLead validates and saves settings.CodexResetLead in minutes.
func SetResetLead(minutes int) error {
	if minutes != 0 && (minutes < settings.CodexResetLeadLeast || minutes > settings.CodexResetLeadMost) {
		return fmt.Errorf("a reset about to expire is used from %d minutes to %d hours before it does, not %d minutes", settings.CodexResetLeadLeast, settings.CodexResetLeadMost/60, minutes)
	}
	s := settings.Load()
	s.CodexResetLead = minutes
	return settings.Save(s)
}

// AutoResetSpent records one persisted weekly auto-reset spend.
type AutoResetSpent struct {
	Until time.Time    `json:"until"`
	At    time.Time    `json:"at"`
	Out   ResetOutcome `json:"outcome"`
}

// AutoResetBook serializes and persists weekly auto-reset spends in
// settings.Dir()/File.
type AutoResetBook struct {
	sync.Mutex
	File  string
	Path  string
	Spent map[string]AutoResetSpent
	Next  map[string]time.Time
}

// DefaultAutoReset is the process-wide weekly auto-reset book.
var DefaultAutoReset = AutoResetBook{File: "codex-autoreset.json"}

var autoResetWait = map[bool]time.Duration{false: time.Minute, true: 10 * time.Minute}

// Where returns the full persisted path in settings.Dir().
func (a *AutoResetBook) Where() string { return filepath.Join(settings.Dir(), a.File) }

// Use spends one of user's resets if look reports weekly exhaustion and a held
// credit and none was already spent in that week.
func (a *AutoResetBook) Use(user string, look func(now time.Time) (week *time.Time, held bool, err error), spend func() (ResetOutcome, error)) (ResetOutcome, error) {
	key := strings.ToLower(user)
	asked := time.Now()
	a.Lock()
	defer a.Unlock()
	a.Load()
	now := time.Now()
	if s, ok := a.Spent[AutoResetAny]; ok && now.Before(s.Until) {
		return ResetOutcome{}, nil
	}
	if s, ok := a.Spent[key]; ok {
		if asked.Before(s.At) {
			return s.Out, nil
		}
		if now.Before(s.Until) {
			return ResetOutcome{}, nil
		}
	}
	if now.Before(a.Next[key]) {
		return ResetOutcome{}, nil
	}
	week, held, err := look(now)
	if err != nil {
		a.Next[key] = now.Add(autoResetWait[true])
		return ResetOutcome{}, err
	}
	if week == nil || !held {
		a.Next[key] = now.Add(autoResetWait[week != nil])
		return ResetOutcome{}, nil
	}
	out, err := spend()
	if err != nil || out.Code != "reset" {
		a.Next[key] = now.Add(autoResetWait[true])
		return out, err
	}
	a.Spent[key] = AutoResetSpent{Until: *week, At: time.Now(), Out: out}
	a.Save()
	return out, nil
}

// WeekUsedUp returns the reset time of an exhausted weekly (>=24h) non-aside
// window in windows, or nil.
func WeekUsedUp(windows []Window, now time.Time) *time.Time {
	for _, w := range windows {
		if w.Span >= 24*time.Hour && !w.Aside && w.Used >= 100 && w.ResetsAt != nil && w.ResetsAt.After(now) {
			return w.ResetsAt
		}
	}
	return nil
}

// Load reads persisted weekly spends when Path changes; caller holds a.Lock.
func (a *AutoResetBook) Load() {
	if a.Path == a.Where() {
		return
	}
	a.Path = a.Where()
	a.Spent, a.Next = map[string]AutoResetSpent{}, map[string]time.Time{}
	b, err := os.ReadFile(a.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	kept := false
	if err == nil {
		if err = json.Unmarshal(b, &a.Spent); err == nil {
			if a.Spent == nil {
				a.Spent = map[string]AutoResetSpent{}
			}
			return
		}
		aside := a.Path + ".bad-" + time.Now().UTC().Format("20060102T150405.000000000")
		if werr := os.WriteFile(aside, b, 0o600); werr != nil {
			err = fmt.Errorf("%w; keeping it aside: %v", err, werr)
		} else {
			kept = true
			err = fmt.Errorf("%w; kept aside as %s", err, aside)
		}
	}
	if a.Spent == nil {
		a.Spent = map[string]AutoResetSpent{}
	}
	now := time.Now()
	uses, uerr := ReadResetsUsed()
	if uerr != nil {
		a.Spent[AutoResetAny] = AutoResetSpent{Until: now.Add(AutoResetWeek), At: now}
		log.Printf("%s: %v; %v too, so no Codex account spends a reset by itself until %s", a.Path, err, uerr, now.Add(AutoResetWeek).Format(time.RFC3339))
	} else {
		for _, u := range uses {
			key := strings.ToLower(u.User)
			if u.Why != ResetUsedWeek || now.Sub(u.At) >= AutoResetWeek || a.Spent[key].At.After(u.At) {
				continue
			}
			a.Spent[key] = AutoResetSpent{Until: u.At.Add(AutoResetWeek), At: u.At, Out: ResetOutcome{Code: "reset", Windows: u.Windows}}
		}
		log.Printf("%s: %v; what was spent is taken from %s", a.Path, err, ResetsUsedPath())
	}
	if kept {
		a.Save()
	}
}

// Save writes live weekly spends atomically; caller holds a.Lock.
func (a *AutoResetBook) Save() {
	now := time.Now()
	for k, s := range a.Spent {
		if now.After(s.Until) {
			delete(a.Spent, k)
		}
	}
	b, _ := json.MarshalIndent(a.Spent, "", "  ")
	_ = os.MkdirAll(settings.Dir(), 0o755)
	if err := WriteChanged(a.Path, append(b, '\n'), 0o644); err != nil {
		log.Printf("writing what a week's auto-use spent to %s: %v", a.Path, err)
	}
}
