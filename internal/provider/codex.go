package provider

// Package bridge to internal/provider/codex preserving Codex credential store
// and keychain access, removed-home / permanent-refusal records, Codex settings
// & credits policy, usage error copy, rate-limit reset credits, and weekly and
// expiring auto-reset engines.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider/codex"
)

type (
	keychain              = codex.Keychain
	securityKeychain      = codex.SecurityKeychain
	codexStoreSetting     = codex.StoreSetting
	codexStoreError       = codex.StoreError
	codexStore            = codex.Store
	codexRefreshGoneError = codex.RefreshGoneError
	codexUsageFailed      = codex.UsageFailed
	ResetCredits          = codex.ResetCredits
	ResetCard             = codex.ResetCard
	ResetOutcome          = codex.ResetOutcome
	ResetUse              = codex.ResetUse
	autoResets            = codex.AutoResetBook
	autoResetSpent        = codex.AutoResetSpent
	expiringResets        = codex.ExpiringResets
)

const (
	codexKeychainService = codex.KeychainService
	CodexAutoReview      = codex.AutoReview
	CreditsOn            = codex.CreditsOn
	CreditsFirst         = codex.CreditsFirst
	CreditsLast          = codex.CreditsLast
	CreditsOff           = codex.CreditsOff
	ResetUsedWeek        = codex.ResetUsedWeek
	ResetUsedExpiring    = codex.ResetUsedExpiring
	ResetUsedByHand      = codex.ResetUsedByHand
	ResetCaseWeek        = codex.ResetCaseWeek
	ResetCaseExpiring    = codex.ResetCaseExpiring
	autoResetAny         = codex.AutoResetAny
	autoResetWeek        = codex.AutoResetWeek
)

var (
	errKeychainRefused   = codex.ErrKeychainRefused
	errKeychainNoAnswer  = codex.ErrKeychainNoAnswer
	errKeychainWaiting   = codex.ErrKeychainWaiting
	errKeychainUnread    = codex.ErrKeychainUnread
	errResetsUntilUnread = codex.ErrResetsUntilUnread
)

// Store & keychain bridges.
func codexKeychainAccount(home string) string { return codex.KeychainAccount(home) }
func readCodexStoreSetting(home string) (codexStoreSetting, error) {
	return codex.ReadStoreSetting(home)
}
func forgetCodexKeychain()               { codex.ForgetKeychain() }
func resetCodexKeychain()                { codex.ResetKeychain() }
func RetryCodexKeychain() error          { return codex.RetryKeychain(codexHome(), ForgetAccounts) }
func codexKeychainUnread(err error) bool { return codex.KeychainUnread(err) }
func readCodexLogin(home string, fresh bool) ([]byte, codexStore, error) {
	return codex.ReadLogin(home, fresh)
}
func saveCodexLogin(home string, b []byte) error       { return codex.SaveLogin(home, b) }
func deleteCodexLogin(home string) error               { return codex.DeleteLogin(home) }
func CodexSignIn(dir string) ([]byte, bool)            { return codex.SignIn(dir) }
func CodexSignInKnown(dir string) ([]byte, bool, bool) { return codex.SignInKnown(dir) }
func CodexKeychainForTest(find func(service, account string) ([]byte, error)) (restore func()) {
	return codex.KeychainForTest(find)
}
func keychainText(out []byte) ([]byte, bool) { return codex.KeychainText(out) }

// Removed homes & permanent refresh-refusal bridges.
func codexAsidePath() string                      { return codex.AsidePath(histDir()) }
func readCodexAside() (map[string]string, error)  { return codex.ReadAside(histDir()) }
func setCodexAside(dir string, auth []byte) error { return codex.SetAside(histDir(), dir, auth) }
func codexSetAside(l savedLogin, m map[string]string) bool {
	return codex.IsSetAside(l.Home, l.Auth, m)
}

func codexGonePath() string                         { return codex.GonePath(histDir()) }
func codexGoneHash(refresh string) string           { return codex.GoneHash(refresh) }
func codexRefreshCode(b []byte) string              { return codex.RefreshCode(b) }
func codexRefreshGone(status int, body []byte) bool { return codex.RefreshGone(status, body) }
func noteCodexSignInGone(dir, refresh string) {
	codex.NoteSignInGone(histDir(), codexHome(), dir, refresh)
}
func forgetCodexSignInGone(dir string) { codex.ForgetSignInGone(histDir(), codexHome(), dir) }
func CodexSignInGone(dir string, auth []byte) (gone, known bool) {
	return codex.SignInGone(histDir(), dir, auth)
}
func noteCodexGoneNow() { codex.NoteGoneNow(histDir(), codexHome()) }
func NoteCodexSignInGoneForTest(dir, refresh string) string {
	return codex.NoteSignInGoneForTest(histDir(), codexHome(), dir, refresh)
}

// Settings, credits, review-free, and usage-words bridges.
func CodexServiceTier() string                    { return codex.ServiceTier(heldSettings()) }
func SetCodexServiceTier(tier string) error       { return codex.SetServiceTier(tier) }
func SetCodexOpen(v string) error                 { return codex.SetOpen(v) }
func CodexClient() string                         { return codex.Client(heldSettings()) }
func SetCodexClient(v string) error               { return codex.SetClient(v) }
func CodexCompactModel() string                   { return codex.CompactModel(heldSettings(), RenamedRef) }
func SetCodexCompactModel(id string) error        { return codex.SetCompactModel(id, Changed) }
func CodexSuggestionsModel() string               { return codex.SuggestionsModel(heldSettings(), RenamedRef) }
func SetCodexSuggestionsModel(id string) error    { return codex.SetSuggestionsModel(id, Changed) }
func ChatGPTReviewFree(model, plan string) bool   { return codex.ChatGPTReviewFree(model, plan) }
func CodexCredits(user string) bool               { return codex.UsesCredits(user) }
func CodexCreditsLast(user string) bool           { return codex.UsesCreditsLast(user) }
func CodexCreditsFirst(user string) bool          { return codex.UsesCreditsFirst(user) }
func SetCodexCredits(user string, on bool) error  { return codex.SetCredits(user, on) }
func CodexCreditsMode(user string) string         { return codex.CreditsMode(user) }
func SetCodexCreditsMode(user, mode string) error { return codex.SetCreditsMode(user, mode) }
func CodexGoesOnCredits(has, unlimited bool, balance string) bool {
	return codex.GoesOnCredits(has, unlimited, balance)
}
func codexUsageWords(err error) error { return codex.UsageWords(err, errNotAsked) }

func (p Provider) codexReviewFree(model string) bool {
	if p.ID != "codex" || p.Account != nil && p.Account.Agent != "codex" {
		return false
	}
	plan := ""
	if p.Account != nil {
		plan = p.Account.Plan
	}
	return codex.ChatGPTReviewFree(model, plan)
}

// HoldCaps gives the configured usage limits and the ChatGPT credits policy
// for a signed-in account.
func HoldCaps(p Provider, agent, user string) WindowCaps {
	c := p.CapsOf(user)
	if agent == "codex" {
		c.Credits = user != "" && !CodexCredits(user)
	}
	return c
}

// Resets & auto-reset policy bridges.
func sortResetCards(cs []ResetCard) { codex.SortResetCards(cs) }
func withResetDetailsWait(ctx context.Context, d time.Duration) context.Context {
	return codex.WithResetDetailsWait(ctx, d)
}
func resetsUsedPath() string              { return codex.ResetsUsedPath() }
func readResetsUsed() ([]ResetUse, error) { return codex.ReadResetsUsed() }
func noteResetUsed(user, why string, out ResetOutcome) error {
	return codex.NoteResetUsed(user, why, out)
}
func ResetsUsed(user string) []ResetUse { return codex.ResetsUsed(user) }

func CodexAutoResetWhen(user string) (week, expiring bool) { return codex.AutoResetWhen(user) }
func CodexAutoReset(user string) bool                      { return codex.AutoResetEnabled(user) }
func AutoResets(agent, user string) bool                   { return codex.AutoResetsEnabled(agent, user) }
func AutoResetsWeek(agent, user string) bool               { return codex.AutoResetsWeek(agent, user) }
func autoResetsExpiring(agent, user string) bool           { return codex.AutoResetsExpiring(agent, user) }
func AutoResetWords(user string) string                    { return codex.AutoResetWords(user) }
func SetCodexAutoReset(user string, on bool) error         { return codex.SetAutoReset(user, on) }
func SetCodexAutoResetCase(user, when string, on bool) error {
	return codex.SetAutoResetCase(user, when, on)
}
func SetCodexResetLead(minutes int) error              { return codex.SetResetLead(minutes) }
func resetLead() time.Duration                         { return codex.ResetLead() }
func resetExpiryNear(lead time.Duration) time.Duration { return codex.ResetExpiryNear(lead) }
func nextResetLook(until, now time.Time) time.Time     { return codex.NextResetLook(until, now) }
func retryResetLook(until, now time.Time) time.Time    { return codex.RetryResetLook(until, now) }
func expiringResetSpent(until, now time.Time, stopped bool, back time.Time) time.Time {
	return codex.ExpiringResetSpent(until, now, stopped, back)
}

func codexWindowsDTO(ws []QuotaWindow) []codex.Window {
	out := make([]codex.Window, len(ws))
	for i, w := range ws {
		out[i] = codex.Window{Used: w.Used, Span: w.Span, Aside: w.Aside, ResetsAt: w.ResetsAt}
	}
	return out
}

func weekUsedUp(windows []QuotaWindow, now time.Time) *time.Time {
	return codex.WeekUsedUp(codexWindowsDTO(windows), now)
}

func resetRunsOut(agent, user string, windows []QuotaWindow, resets *ResetCredits) time.Time {
	return codex.ResetRunsOut(agent, user, codexWindowsDTO(windows), resets)
}

func spendExpiringNow(windows []QuotaWindow, resets *ResetCredits, now time.Time) (string, bool) {
	q := SubscriptionQuota{Windows: windows}
	return codex.SpendExpiringNow(codexWindowsDTO(windows), resets, now, usedUp(q, now), BackAt(q, now))
}

func codexResets(ctx context.Context, base, token, accountID string, count int) *ResetCredits {
	return codex.FetchResets(ctx, base, count, func(ctx context.Context, u string, dst any) error {
		return accountJSON(ctx, u, token, codexAccountHeaders(accountID), dst)
	})
}

// CodexSignedIn is the ChatGPT account Codex is signed in to now.
func CodexSignedIn() (string, bool) {
	l, ok := liveLogin("codex")
	return l.User, ok
}

// UseCodexReset spends the soonest-expiring rate-limit reset of user.
func UseCodexReset(ctx context.Context, user string) (ResetOutcome, error) {
	return useCodexReset(ctx, user, ResetUsedByHand)
}

// UseCodexResetCard spends the chosen reset credit ID (or soonest when "").
func UseCodexResetCard(ctx context.Context, user, credit string) (ResetOutcome, error) {
	return spendCodexReset(ctx, user, credit, ResetUsedByHand)
}

// SpendCodexReset spends a reset by hand and waits briefly for allowances to update.
func SpendCodexReset(ctx context.Context, user, credit string) (ResetOutcome, error) {
	out, err := UseCodexResetCard(ctx, user, credit)
	if err != nil || out.Code != "reset" {
		return out, err
	}
	who := user
	if who == "" {
		who, _ = CodexSignedIn()
	}
	wait, done := context.WithTimeout(ctx, 10*time.Second)
	AwaitAllowance(wait, "codex", who)
	done()
	return out, nil
}

func useCodexReset(ctx context.Context, user, why string) (ResetOutcome, error) {
	return spendCodexReset(ctx, user, "", why)
}

func consumeCodexReset(ctx context.Context, base, token, accountID, credit, id string) (ResetOutcome, error) {
	return codex.ConsumeReset(ctx, base, token, codexAccountHeaders(accountID), credit, id, Keyed(http.DefaultClient))
}

func spendCodexReset(ctx context.Context, user, credit, why string) (ResetOutcome, error) {
	user, tok, accountID, err := codexUserToken(ViaLogin(ctx, "codex", user), user)
	if err != nil {
		return ResetOutcome{}, err
	}
	ctx = ViaLogin(ctx, "codex", user)
	base := strings.TrimSuffix(CodexBase, "/codex")
	var w codex.ResetsWire
	if err := accountJSON(ctx, base+"/wham/rate-limit-reset-credits", tok, codexAccountHeaders(accountID), &w); err != nil {
		return ResetOutcome{}, fmt.Errorf("couldn't read which reset runs out first, so none was used: %w", err)
	}
	if credit == "" {
		credit, _ = w.First()
		if credit == "" {
			return ResetOutcome{Code: "no_credit"}, nil
		}
	} else if !w.Held(credit) {
		return ResetOutcome{}, errors.New("that reset is no longer on the account, so none was used")
	}
	out, err := consumeCodexReset(ctx, base, tok, accountID, credit, codex.NewRedeemID())
	if err != nil {
		return out, err
	}
	StaleAllowance("codex", user)
	if out.Code == "reset" {
		renewedNow("codex", user)
		if err := codex.NoteResetUsed(user, why, out); err != nil {
			log.Printf("Codex reset of %s spent, but keeping the record of it failed: %v", user, err)
		}
	}
	subscriptionUsageCache.Lock()
	subscriptionUsageCache.at = time.Time{}
	subscriptionUsageCache.data = nil
	subscriptionUsageCache.Unlock()
	toldUsage()
	return out, nil
}

func codexUserToken(ctx context.Context, user string) (who, tok, accountID string, err error) {
	who, tok, accountID, _, err = codexUserSign(ctx, user)
	return who, tok, accountID, err
}

func codexUserSign(ctx context.Context, user string) (who, tok, accountID string, renew codexRenew, err error) {
	if live, ok := liveLogin("codex"); user == "" || ok && strings.EqualFold(live.User, user) {
		tok, accountID, err = codexToken(ctx, codexHome())
		renew = func(ctx context.Context, stale string) (string, string, error) {
			return codexTokenRenewing(ctx, codexHome(), stale)
		}
		return live.User, tok, accountID, renew, err
	}
	for _, l := range Logins("codex") {
		if strings.EqualFold(l.User, user) {
			who := l.User
			tok, accountID, err = savedLoginToken(ctx, "codex", who)
			renew = func(ctx context.Context, stale string) (string, string, error) {
				return renewSavedLoginFrom(ctx, "codex", who, stale)
			}
			return who, tok, accountID, renew, err
		}
	}
	return "", "", "", nil, fmt.Errorf("no Codex account %q", user)
}

func codexUserWindows(ctx context.Context, user string) (who string, windows []QuotaWindow, resets *ResetCredits, err error) {
	who, tok, accountID, renew, err := codexUserSign(ViaLogin(ctx, "codex", user), user)
	if err != nil {
		return who, nil, nil, err
	}
	_, windows, resets, _, _, err = codexWindowsRenewing(ViaLogin(ctx, "codex", who), tok, accountID, renew)
	return who, windows, resets, err
}

// AutoUseCodexReset spends one reset if user's weekly window is exhausted and
// weekly auto-reset is enabled.
func AutoUseCodexReset(ctx context.Context, user string) (ResetOutcome, error) {
	if user == "" {
		live, ok := liveLogin("codex")
		if !ok {
			return ResetOutcome{}, nil
		}
		user = live.User
	}
	if week, _ := codex.AutoResetWhen(user); !week {
		return ResetOutcome{}, nil
	}
	var who string
	return codex.DefaultAutoReset.Use(user, func(now time.Time) (*time.Time, bool, error) {
		var windows []QuotaWindow
		var resets *ResetCredits
		var err error
		who, windows, resets, err = codexUserWindows(ctx, user)
		if err != nil {
			return nil, false, err
		}
		return weekUsedUp(windows, now), resets != nil && resets.Count > 0, nil
	}, func() (ResetOutcome, error) { return useCodexReset(ctx, who, ResetUsedWeek) })
}

// SpendExpiringCodexResets checks auto-reset accounts and spends any reset
// credit about to expire unused.
func SpendExpiringCodexResets(ctx context.Context) {
	codex.SpendExpiring(ctx, leftAlone("codex"), func(ctx context.Context, user string) (string, []codex.Window, *ResetCredits, bool, time.Time, error) {
		who, windows, resets, err := codexUserWindows(ctx, user)
		if err != nil {
			return who, nil, nil, false, time.Time{}, err
		}
		q := SubscriptionQuota{Windows: windows}
		now := time.Now()
		return who, codexWindowsDTO(windows), resets, usedUp(q, now), BackAt(q, now), nil
	}, spendCodexReset)
}

// KeepResetsFromRunningOut periodically runs SpendExpiringCodexResets until ctx ends.
func KeepResetsFromRunningOut(ctx context.Context) {
	codex.KeepResetsFromRunningOut(ctx, SpendExpiringCodexResets)
}
