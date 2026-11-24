package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// What the ChatGPT backend says of a Codex account as it answers one of
// magpie's turns is kept as the account's usage (provider.NoteCodexLimits),
// so its usage cap holds it from the next turn on rather than once
// /wham/usage is read again (#1295). It says it as Codex 0.160.1 reads it
// (codex-api's rate-limit parsing, RateLimitEvent): headers
// x-codex-primary-used-percent, -window-minutes and -reset-at (and
// secondary-), and a codex.rate_limits event ahead of the reply,
// {"rate_limits":{"primary":{"used_percent","window_minutes","reset_at"},
// "secondary":…}}, with metered_limit_name naming a limit other than the
// account's own.

// noteLimitsHook overrides provider.NoteCodexLimits for tests.
var noteLimitsHook hook.Slot[func(agent, user string, ls []provider.CodexLimit)]

// SetNoteLimits overrides the Codex rate-limit recorder for tests and returns a restore function.
func SetNoteLimits(fn func(agent, user string, ls []provider.CodexLimit)) func() {
	return noteLimitsHook.Set(fn)
}

func noteLimits(agent, user string, ls []provider.CodexLimit) {
	if fn, ok := noteLimitsHook.Get(); ok {
		fn(agent, user, ls)
		return
	}
	provider.NoteCodexLimits(agent, user, ls)
}

// noteCreditsHook overrides provider.NoteCodexCredits for tests.
var noteCreditsHook hook.Slot[func(agent, user string, on bool)]

// SetNoteCredits overrides the Codex credits recorder for tests and returns a restore function.
func SetNoteCredits(fn func(agent, user string, on bool)) func() {
	return noteCreditsHook.Set(fn)
}

func noteCredits(agent, user string, on bool) {
	if fn, ok := noteCreditsHook.Get(); ok {
		fn(agent, user, on)
		return
	}
	provider.NoteCodexCredits(agent, user, on)
}

// codexLimitsScan is as far into a reply its codex.rate_limits event is
// looked for: it comes ahead of the reply.
const codexLimitsScan = 64 << 10

// HeardLimits keeps what res says of p's Codex account.
func HeardLimits(p provider.Provider, res *http.Response) {
	if p.Account == nil || p.Account.Agent != "codex" || res == nil {
		return
	}
	agent, user := p.Account.UsageAgent(), p.Account.User
	now := time.Now()
	NoteAnswered(agent, user, now)
	if ls := HeaderLimits(res.Header, now); len(ls) > 0 {
		noteLimits(agent, user, ls)
	}
	HeardCredits(p, res.Header)
	if res.Body != nil && res.StatusCode < 300 {
		res.Body = &LimitsTap{ReadCloser: res.Body, Note: func(ls []provider.CodexLimit) {
			noteLimits(agent, user, ls)
		}, Credits: func(on bool) {
			noteCredits(agent, user, on)
		}}
	}
}

// HeardCredits keeps what h, a reply to p's Codex account, says of
// its credits (HeaderCredits): ChatGPT says them on the 429 that
// turns a turn away as out of the allowance too, which is then asked
// again on them (creditsAgain) rather than the account benched.
func HeardCredits(p provider.Provider, h http.Header) {
	if p.Account == nil || p.Account.Agent != "codex" || p.Account.User == "" {
		return
	}
	if on, ok := HeaderCredits(h); ok {
		noteCredits(p.Account.UsageAgent(), p.Account.User, on)
	}
}

// HeaderCredits is whether the account goes on past its allowance on
// credits, as the x-codex-credits-* headers tell it, and whether they do:
// as Codex 0.160.1 reads them (codex-api's parse_credits_snapshot), both
// has-credits and unlimited said ("true"/"false", "1"/"0"), the balance
// not needed. None when x-codex-active-limit names the image allowance,
// whose headers they then are (HeaderLimits).
func HeaderCredits(h http.Header) (on, ok bool) {
	if ImageLimitName(h.Get("x-codex-active-limit")) {
		return false, false
	}
	has, ok1 := headerBool(h.Get("x-codex-credits-has-credits"))
	unlimited, ok2 := headerBool(h.Get("x-codex-credits-unlimited"))
	if !ok1 || !ok2 {
		return false, false
	}
	return provider.CodexGoesOnCredits(has, unlimited, h.Get("x-codex-credits-balance")), true
}

// headerBool reads a header's bool as Codex does (parse_header_bool).
func headerBool(v string) (bool, bool) {
	v = strings.TrimSpace(v)
	switch {
	case strings.EqualFold(v, "true") || v == "1":
		return true, true
	case strings.EqualFold(v, "false") || v == "0":
		return false, true
	}
	return false, false
}

// EventCredits is what a codex.rate_limits event's data tells of the
// account's credits ({"credits":{"has_credits","unlimited","balance"}}),
// as HeaderCredits; none for any other event, or one of a limit
// other than the account's own.
func EventCredits(data []byte) (on, ok bool) {
	var ev struct {
		Type    string `json:"type"`
		Metered string `json:"metered_limit_name"`
		Credits *struct {
			Has       *bool   `json:"has_credits"`
			Unlimited *bool   `json:"unlimited"`
			Balance   *string `json:"balance"`
		} `json:"credits"`
	}
	if json.Unmarshal(data, &ev) != nil || ev.Type != "codex.rate_limits" || ev.Credits == nil || ev.Credits.Has == nil || ev.Credits.Unlimited == nil {
		return false, false
	}
	if m := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(ev.Metered)), "-", "_"); m != "" && m != "codex" {
		return false, false
	}
	balance := ""
	if ev.Credits.Balance != nil {
		balance = *ev.Credits.Balance
	}
	return provider.CodexGoesOnCredits(*ev.Credits.Has, *ev.Credits.Unlimited, balance), true
}

// LearnAgain is how long a Codex account not known that answered is
// not put first again to be learned (learns): its reply told nothing of
// the week, or the reading still fails.
const LearnAgain = time.Hour

// codexAnswered is when each Codex account last answered, by
// agent/lower-cased user.
var codexAnswered = struct {
	sync.Mutex
	m map[string]time.Time
}{m: map[string]time.Time{}}

func NoteAnswered(agent, user string, now time.Time) {
	codexAnswered.Lock()
	codexAnswered.m[agent+"/"+strings.ToLower(user)] = now
	codexAnswered.Unlock()
}

// AnsweredLately: user answered within codexLearnAgain of now.
func AnsweredLately(agent, user string, now time.Time) bool {
	codexAnswered.Lock()
	at, ok := codexAnswered.m[agent+"/"+strings.ToLower(user)]
	codexAnswered.Unlock()
	return ok && now.Sub(at) < LearnAgain
}

// ResetAnswered replaces the answered-timestamp cache with an empty map for
// tests and returns a restore function.
func ResetAnswered() func() {
	codexAnswered.Lock()
	was := codexAnswered.m
	codexAnswered.m = map[string]time.Time{}
	codexAnswered.Unlock()
	return func() {
		codexAnswered.Lock()
		codexAnswered.m = was
		codexAnswered.Unlock()
	}
}

// HeaderLimits are the windows the x-codex-primary-* and
// x-codex-secondary-* headers tell; one that doesn't say how long it runs
// is left out, as no window read can be told to be it. None when
// x-codex-active-limit names the image allowance, whose window they then
// are (ImageHeaderLimit).
func HeaderLimits(h http.Header, now time.Time) []provider.CodexLimit {
	if ImageLimitName(h.Get("x-codex-active-limit")) {
		// the x-codex-* windows are the image allowance's (#6412)
		return nil
	}
	return headerLimitsOf(h, "x-codex-", now)
}

// headerLimitsOf are the windows of the header family fam (x-codex-,
// x-imagegen-premium-) tells: its primary- and secondary- ones.
func headerLimitsOf(h http.Header, fam string, now time.Time) []provider.CodexLimit {
	var out []provider.CodexLimit
	for _, which := range []string{"primary", "secondary"} {
		pre := fam + which + "-"
		used, err := strconv.ParseFloat(strings.TrimSpace(h.Get(pre+"used-percent")), 64)
		if err != nil {
			continue
		}
		mins, err := strconv.ParseInt(strings.TrimSpace(h.Get(pre+"window-minutes")), 10, 64)
		if err != nil || mins <= 0 {
			continue
		}
		l := provider.CodexLimit{Used: used, Span: time.Duration(mins) * time.Minute}
		if at, err := strconv.ParseInt(strings.TrimSpace(h.Get(pre+"reset-at")), 10, 64); err == nil && at > 0 {
			l.Resets = time.Unix(at, 0)
		} else if after, err := strconv.ParseInt(strings.TrimSpace(h.Get(pre+"reset-after-seconds")), 10, 64); err == nil && after > 0 {
			l.Resets = now.Add(time.Duration(after) * time.Second).Round(0)
		}
		out = append(out, l)
	}
	return out
}

// EventLimits are the windows a codex.rate_limits event's data tells,
// nil for any other event, and for one of a limit other than the
// account's own (metered_limit_name: a model's own allowance).
func EventLimits(data []byte, now time.Time) []provider.CodexLimit {
	type window struct {
		Used       *float64 `json:"used_percent"`
		Minutes    int64    `json:"window_minutes"`
		ResetAt    int64    `json:"reset_at"`
		ResetAfter int64    `json:"reset_after_seconds"`
	}
	var ev struct {
		Type       string `json:"type"`
		Metered    string `json:"metered_limit_name"`
		RateLimits *struct {
			Primary   *window `json:"primary"`
			Secondary *window `json:"secondary"`
		} `json:"rate_limits"`
	}
	if json.Unmarshal(data, &ev) != nil || ev.Type != "codex.rate_limits" || ev.RateLimits == nil {
		return nil
	}
	if m := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(ev.Metered)), "-", "_"); m != "" && m != "codex" {
		return nil
	}
	var out []provider.CodexLimit
	for _, w := range []*window{ev.RateLimits.Primary, ev.RateLimits.Secondary} {
		if w == nil || w.Used == nil || w.Minutes <= 0 {
			continue
		}
		l := provider.CodexLimit{Used: *w.Used, Span: time.Duration(w.Minutes) * time.Minute}
		if w.ResetAt > 0 {
			l.Resets = time.Unix(w.ResetAt, 0)
		} else if w.ResetAfter > 0 {
			l.Resets = now.Add(time.Duration(w.ResetAfter) * time.Second).Round(0)
		}
		out = append(out, l)
	}
	return out
}

// LimitsTap passes a reply on as it comes, looking in its first
// codexLimitsScan bytes for a codex.rate_limits event.
type LimitsTap struct {
	io.ReadCloser
	Note func([]provider.CodexLimit)
	// Credits: what the event said of the account's credits
	// (EventCredits), when it said
	Credits func(on bool)
	buf     []byte
	done    bool
}

func (t *LimitsTap) Read(p []byte) (int, error) {
	n, err := t.ReadCloser.Read(p)
	if n > 0 && !t.done {
		t.buf = append(t.buf, p[:n]...)
		t.look()
	}
	return n, err
}

// look reads the whole lines seen so far for the event.
func (t *LimitsTap) look() {
	for {
		i := bytes.IndexByte(t.buf, '\n')
		if i < 0 {
			break
		}
		line := bytes.TrimSpace(t.buf[:i])
		t.buf = t.buf[i+1:]
		data, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok || !wirejson.BodyHas(data, `"codex.rate_limits"`) {
			continue
		}
		if ls := EventLimits(bytes.TrimSpace(data), time.Now()); len(ls) > 0 {
			t.Note(ls)
		}
		if on, ok := EventCredits(bytes.TrimSpace(data)); ok && t.Credits != nil {
			t.Credits(on)
		}
		t.done, t.buf = true, nil
		return
	}
	if len(t.buf) > codexLimitsScan {
		t.done, t.buf = true, nil
	}
}
