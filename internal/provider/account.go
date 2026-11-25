package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/filelock"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Account is the signed-in agent behind a provider.
type Account struct {
	Agent string `json:"agent"`          // codex or plugin
	User  string `json:"user"`           // who is signed in: an email, a GitHub login
	Plan  string `json:"plan,omitempty"` // the subscription, when the agent says

	// Stream is set when the backend only streams; magpie then translates
	// a non-streaming request instead of relaying it.
	Stream bool `json:"-"`

	// token is set on a saved sign-in in use beside the agent's own (see
	// logins_on.go): the access token to run the agent's binary with.
	token func(ctx context.Context) (string, error)

	// codeAssist is the Gemini API base a plugin uses for Code Assist.
	codeAssist string

	sign func(ctx context.Context, req *http.Request, body []byte) error
	// renew is set on a ChatGPT account: its sign-in refreshed in place of
	// stale, the access token the backend just called expired while it
	// had time left (codexTokenRenewing, renewSavedLogin).
	renew  func(ctx context.Context, stale string) (tok, accountID string, err error)
	body   func(body []byte) []byte // request tweaks the backend insists on
	models func() []catalog.Model
	fetch  func(ctx context.Context) ([]catalog.Model, error)

	// listedOnly is set on a ChatGPT account: the backend serves none of
	// the models its list leaves out ("The 'gpt-5.5' model is not
	// supported when using Codex with a ChatGPT account", #4772), so a
	// pick the fetched list doesn't have isn't offered.
	listedOnly bool

	// plugin is set on a plugin's provider (plugins.go), and transport
	// carries its requests: the plugin's fetch.
	plugin    *plugin.Provider
	pluginKey string // the account's key in plugin-auth.json
	transport func(req *http.Request) (*http.Response, error)
}

// APIs lists the protocols that serve model. An explicit model setting
// takes precedence over the provider's catalog. A nil result leaves the
// choice to the provider's available endpoints.
func (p Provider) APIs(model string) []Protocol { return p.apisAmong(p.Speaks(), model) }

// apisAmong is APIs with the protocols p speaks found already.
func (p Provider) apisAmong(speaks []Protocol, model string) []Protocol {
	// the one the user said it is asked on, whatever the list says
	if proto, ok := p.apiSet(model); ok {
		if proto, ok := p.modelAPIAmong(len(speaks), proto); ok {
			return []Protocol{proto}
		}
	}
	return p.ListedAPIs(model)
}

// ListedAPIs are the APIs model is served on as its vendor says, whatever
// the user set: what APIs gives with nothing set (the editor's Auto).
func (p Provider) ListedAPIs(model string) []Protocol {
	if p.IsPlugin() {
		return p.pluginAPIs(model)
	}
	// asked for every model of every agent: looked up, not the list
	// copied and scanned for each (2,500 models' /v1/models took 3s)
	for _, m := range p.liveByID(model) {
		if len(m.APIs) > 0 {
			out := make([]Protocol, len(m.APIs))
			for i, a := range m.APIs {
				out[i] = Protocol(a)
			}
			return out
		}
	}
	return nil
}

// Sign authenticates a request to the provider, refreshing what needs it.
// Plain providers get their key; accounts get the agent's tokens.
func (p Provider) Sign(ctx context.Context, req *http.Request, proto Protocol, body []byte) error {
	if p.Account != nil && settings.AccountDiscoveryOff() && !p.publicAccount() {
		return errAccountDiscoveryOff
	}
	ctx = p.Via(ctx) // a sign-in refreshed on the way goes through its proxy
	// the agent's own headers the provider lists (PassHeaders), before an
	// account's signing, which has the last word on its own
	passed := p.passClientHeaders(ctx, req.Header)
	if p.Account != nil && p.Account.sign != nil {
		return p.Account.sign(ctx, req, body)
	}
	for k, v := range AuthHeaders(p, proto) {
		req.Header.Set(k, v)
	}
	// The user's own headers ride on plain key+URL providers, after auth so
	// they can override a default when a gateway insists on a private scheme.
	// Written with the name as the user typed it — some gateways match
	// header names case-sensitively — in place of the same header in any
	// other case (PutUserHeader), so it is sent once, theirs.
	// A list the request has its own of (anthropic-beta) is added to, not
	// replaced: the user's betas go after those the agent asked.
	// ${sessionId} and ${threadId} in a value are the conversation's
	// (conversation.go).
	for k, v := range p.SentHeaders(ctx) {
		if slices.ContainsFunc(passed, func(n string) bool { return strings.EqualFold(n, k) }) {
			continue // the agent sent its own, which stands over the user's fixed one
		}
		if ListHeader(k) {
			MergeList(req.Header, k, v)
			continue
		}
		catalog.PutUserHeader(req.Header, k, v)
	}
	// a remote magpie is always sent its key as x-api-key, which no header
	// of the user's replaces: their Authorization (a proxy's) goes on
	// without taking the key away (remoteKey)
	if p.IsRemoteMagpie() && p.Key != "" {
		remoteKey(req.Header, p.Key)
	}
	return nil
}

// ListHeader is a header whose value is a comma-separated list the request
// has its own of, which a provider's header of the same name adds to:
// anthropic-beta, the betas an agent asks on each request.
func ListHeader(name string) bool { return strings.EqualFold(name, "anthropic-beta") }

// MergeList writes name in h as the items h has under it, in any case,
// followed by those of add: comma-separated, each once, empty ones left
// out, under name as written.
func MergeList(h http.Header, name, add string) {
	var vals []string
	for _, k := range slices.Sorted(maps.Keys(h)) {
		if strings.EqualFold(k, name) {
			vals = append(vals, h[k]...)
			delete(h, k)
		}
	}
	var out []string
	for _, v := range append(vals, add) {
		for _, it := range strings.Split(v, ",") {
			if it = strings.TrimSpace(it); it != "" && !slices.Contains(out, it) {
				out = append(out, it)
			}
		}
	}
	if len(out) > 0 {
		h[name] = []string{strings.Join(out, ",")}
	}
}

func bodyModel(body []byte) string {
	var request struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &request)
	return request.Model
}

// Prepare adjusts a request body the way the backend wants it.
func (p Provider) Prepare(body []byte) []byte {
	if p.Account != nil && p.Account.body != nil {
		return p.Account.body(body)
	}
	return body
}

// Exclusion is a sign-in magpie found but will not offer as a provider.
type Exclusion struct {
	Agent    string `json:"agent"`
	Provider string `json:"provider,omitempty"` // set when the user removed it; saving it brings it back
	// Name is the removed provider's, for a sign-in no agent names: a
	// plugin's, whose Agent is "plugin" (#694)
	Name string `json:"name,omitempty"`
	Why  string `json:"why"`
	// SignedOut: the agent has accounts saved in magpie but isn't signed
	// in where magpie looks, and so none of them is offered.
	SignedOut bool `json:"signedOut,omitempty"`
	// Users names those saved accounts (no secrets), so they can be
	// removed from magpie while none of them is offered.
	Users []string `json:"users,omitempty"`
	// Quiet: the user asked not to be reminded of it; only the Add sheet
	// offers it back.
	Quiet bool `json:"quiet,omitempty"`
	// Tucked: hidden from the Add sheet too, but for its "Show N hidden"
	// and a search by name (#116).
	Tucked bool `json:"tucked,omitempty"`
	// Retry: the keychain didn't give Codex's sign-in (refused, no
	// answer, or its prompt still up); Try again asks it once more
	// (RetryCodexKeychain, #2367).
	Retry bool `json:"retry,omitempty"`
}

// Excluded lists sign-ins magpie detects but leaves out: the accounts the
// user removed from magpie, and the saved accounts of an agent that isn't
// signed in here (a magpie serve under another HOME, say).
func Excluded() []Exclusion {
	var out []Exclusion
	forgot := map[string]bool{}
	for _, p := range storedFile().Providers {
		forgot[p.ID] = p.Forgot
	}
	for _, a := range Hidden() {
		if forgot[a.ID] {
			continue
		}
		x := Exclusion{Agent: a.Account.Agent, Provider: a.ID, Why: "You removed it from magpie.", Quiet: a.Quiet, Tucked: a.Tucked}
		if a.IsPlugin() {
			x.Name = a.Name
		}
		out = append(out, x)
	}
	return append(out, savedButSignedOut()...)
}

type refreshRefused string

func (e refreshRefused) Error() string { return string(e) }

// refreshFailed is a refresh that didn't go through: refused when the vendor
// turned the token down (400 invalid_grant, 401), a hiccup otherwise — a 403
// is as likely a proxy or bot check in the way as the vendor's answer.
func refreshFailed(status int, agent, msg string) error {
	if status == http.StatusBadRequest || status == http.StatusUnauthorized {
		return refreshRefused(msg)
	}
	return fmt.Errorf("%s token refresh failed (HTTP %d)", agent, status)
}

// BuiltinSubscription reports whether Magpie serves an ID as a built-in subscription.
func BuiltinSubscription(id string) bool { return id == "codex" }

// Accounts lists the ChatGPT subscription and signed-in plugin providers.
func Accounts() []Provider {
	if settings.AccountDiscoveryOff() {
		return pluginAccounts() // the public plugins' alone (publicPlugin)
	}
	rememberLogins(false)
	home, _ := os.UserHomeDir()
	var out []Provider
	if p, ok := codexAccount(home); ok {
		out = append(out, p)
	}
	return append(out, pluginAccounts()...)
}

func readJSON(path string, v any) bool {
	b, err := readAccountFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, v) == nil
}

// jwtClaims decodes the payload of a JWT without checking it; the
// tokens are the user's own, only their expiry and subject matter here.
func jwtClaims(tok string) map[string]any {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

func claimString(m map[string]any, keys ...string) string {
	var v any = m
	for _, k := range keys {
		mm, ok := v.(map[string]any)
		if !ok {
			return ""
		}
		v = mm[k]
	}
	s, _ := v.(string)
	return s
}

// ---- Codex CLI: a ChatGPT account ----------------------------------------------

const codexClientID = "app_EMoamEEZ73f0CkXaXp7hrann" // Codex CLI's own OAuth client

// codexTokenURL is where ChatGPT's tokens are issued and refreshed; a var
// so tests can point it elsewhere.
var codexTokenURL = "https://auth.openai.com/oauth/token"

// CodexTokenURLForTest points ChatGPT's token endpoint at a test server,
// for the CLI's tests; the func it returns puts it back.
func CodexTokenURLForTest(u string) func() {
	old := codexTokenURL
	codexTokenURL = u
	return func() { codexTokenURL = old }
}

// CodexBase is where a ChatGPT account's Codex requests go; a var so tests
// can point it elsewhere.
var CodexBase = "https://chatgpt.com/backend-api/codex"

// codexMu keeps two refreshes of a Codex sign-in from running at once,
// in this magpie and across magpies: the refresh token rotates, and the
// second would send the one the first spent (refresh_token_reused). Two
// magpies run at once while a restart hands the gateway over (xuanwo on
// X), and beside a magpie run from a terminal. The sign-in is read after
// it is taken, so one refreshed meanwhile is used as it is.
var codexMu = filelock.Mutex{Path: func() string { return loginsPath() + ".codex.lock" }}

type codexAuth struct {
	AuthMode string `json:"auth_mode"`
	Tokens   struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		AccountID    string `json:"account_id"`
	} `json:"tokens"`
}

func codexAccount(home string) (Provider, bool) {
	if settings.AccountDiscoveryOff() {
		return Provider{}, false
	}
	dir := appdir.CodexHomeIn(home)
	// where Codex's config.toml keeps it: auth.json, or the macOS
	// keychain item (#2367)
	b, _, err := readCodexLogin(dir, false)
	var a codexAuth
	if err != nil || json.Unmarshal(b, &a) != nil || a.Tokens.AccessToken == "" || a.AuthMode == "apikey" {
		return Provider{}, false
	}
	id := jwtClaims(a.Tokens.IDToken)
	acct := &Account{Agent: "codex", Stream: true,
		User: codexUser(id), Plan: claimString(id, "https://api.openai.com/auth", "chatgpt_plan_type")}
	if acct.User == "" {
		acct.User = "ChatGPT"
	} else {
		// as it is saved, as liveLogin names it: a second Team seat of
		// the email is "email · Team · <workspace>" (#1424)
		acct.User = codexLiveName(acct.User, bytes.TrimSpace(b))
	}
	acct.sign = codexSign(func(ctx context.Context) (string, string, error) { return codexToken(ctx, dir) })
	acct.renew = func(ctx context.Context, stale string) (string, string, error) {
		return codexTokenRenewing(ctx, dir, stale)
	}
	acct.body = codexBody
	acct.models = catalog.Codex
	acct.listedOnly = true
	acct.fetch = func(ctx context.Context) ([]catalog.Model, error) {
		ms, ver, err := codexModelsAsked(ctx, acct.sign)
		if err != nil {
			return nil, err
		}
		catalog.SaveLiveAsked(accountModels("codex", acct.User), CodexBase, ver, ms)
		codexFetchSaved(ctx)
		ms = codexPoolModels(ms)
		return ms, catalog.SaveLive("codex", CodexBase, ms)
	}
	return Provider{ID: "codex", Name: "Codex", Icon: "codex-color", Responses: CodexBase, Website: "https://chatgpt.com/codex", Account: acct}, true
}

// codexToken returns a usable access token for the Codex home dir,
// refreshing it through OpenAI when it is about to expire. A refresh
// rotates the tokens, so the new ones go back where Codex keeps its
// sign-in (auth.json or the keychain item, codexStore.write) for Codex to
// find.
func codexToken(ctx context.Context, dir string) (tok, accountID string, err error) {
	return codexTokenRenewing(ctx, dir, "")
}

// codexTokenAsKept is the access token Codex keeps in dir, as it is: an
// expired one is an error, not refreshed, for a sign-in magpie leaves to
// Codex (leftAlone), which renews it itself.
func codexTokenAsKept(dir string) (tok, accountID string, err error) {
	b, _, err := readCodexLogin(dir, false)
	if err != nil {
		return "", "", err
	}
	var a codexAuth
	if json.Unmarshal(b, &a) != nil || a.Tokens.AccessToken == "" {
		return "", "", errors.New("Codex is signed out; run codex login")
	}
	if exp, _ := jwtClaims(a.Tokens.AccessToken)["exp"].(float64); exp != 0 && !time.Now().Before(time.Unix(int64(exp), 0)) {
		return "", "", errors.New("Codex's sign-in has expired; Codex renews it as it runs")
	}
	return a.Tokens.AccessToken, codexAccountID(a), nil
}

// CodexSignInAsKept is the access token and account id of the ChatGPT
// sign-in Codex keeps, as it is (codexTokenAsKept): an expired one is an
// error, left to Codex to renew.
func CodexSignInAsKept() (tok, accountID string, err error) {
	return codexTokenAsKept(codexHome())
}

// codexTokenRenewing is codexToken, and with stale, the access token the
// backend just answered 401 "token expired" for while its exp was still
// ahead (willz on Discord, #2973: a Team account's), refreshes the
// sign-in all the same. Unless the store holds another token by now,
// refreshed meanwhile by Codex or another request, which is returned
// instead: its refresh token is the one spent already.
func codexTokenRenewing(ctx context.Context, dir, stale string) (tok, accountID string, err error) {
	codexMu.Lock()
	defer codexMu.Unlock()
	// a refresh asked for: the store's own, not a kept read
	b, st, err := readCodexLogin(dir, stale != "")
	var a codexAuth
	if err == nil && json.Unmarshal(b, &a) == nil && a.Tokens.AccessToken != "" {
		if stale != "" {
			if a.Tokens.AccessToken != stale {
				return a.Tokens.AccessToken, codexAccountID(a), nil
			}
		} else if exp, _ := jwtClaims(a.Tokens.AccessToken)["exp"].(float64); exp == 0 || time.Until(time.Unix(int64(exp), 0)) > 5*time.Minute {
			return a.Tokens.AccessToken, codexAccountID(a), nil
		} else if st.Keychain() {
			// about to be refreshed: the store's own, not a kept read,
			// which Codex may have rotated since (its refresh token spent)
			b, st, err = readCodexLogin(dir, true)
			a = codexAuth{}
			if err == nil && json.Unmarshal(b, &a) == nil && a.Tokens.AccessToken != "" {
				if exp, _ := jwtClaims(a.Tokens.AccessToken)["exp"].(float64); exp == 0 || time.Until(time.Unix(int64(exp), 0)) > 5*time.Minute {
					return a.Tokens.AccessToken, codexAccountID(a), nil
				}
			}
		}
	}
	var se *codexStoreError
	if errors.As(err, &se) {
		return "", "", se
	}
	var raw map[string]any
	if err != nil || a.Tokens.AccessToken == "" || json.Unmarshal(b, &raw) != nil {
		return "", "", errors.New("Codex is signed out; run codex login")
	}
	accountID = codexAccountID(a)
	reason := codexRefreshExpiry
	if stale != "" {
		reason = codexRefreshRecovery
	}
	tok, err = codexRefresh(ctx, raw, reason)
	if err != nil {
		// OpenAI refused this sign-in for good: Codex is signed out to
		// magpie's wiring until it is signed in again (#4308)
		if errors.As(err, new(codexRefreshGoneError)) {
			noteCodexSignInGone(dir, a.Tokens.RefreshToken)
		}
		return "", "", err
	}
	forgetCodexSignInGone(dir)
	// keep every other field as Codex wrote it. auth.json is the user's
	// own sign-in, which Codex CLI and the Codex app read: written beside
	// it, flushed and renamed in, never truncated in place, so a machine
	// going down mid-write leaves the old one whole and a file held for a
	// moment on Windows is waited out (#2239, #1505). A write that still
	// fails loses the rotation, said in the log; the fresh access token in
	// hand still serves this request.
	//
	// Only over the sign-in this refresh started from, though. The refresh
	// is a network round trip, and the store may hold another sign-in by
	// now: Codex signed in to another account (the Codex app's own
	// sign-in, or a magpie outside codexMu), or signed out. Writing the
	// refreshed one over it switched Codex back to the account it had
	// been switched off (darwish4021 on Discord: "switched my account").
	// The fresh access token still serves the request in hand.
	if now, _, err := readCodexLogin(dir, true); err != nil || !sameRefreshToken(now, a.Tokens.RefreshToken) {
		log.Printf("codex: the sign-in in %s changed while %s was being refreshed; the refresh is not written over it", dir, accountID)
		return tok, accountID, nil
	}
	if out, err := json.MarshalIndent(raw, "", "  "); err == nil {
		if werr := st.Write(out); werr != nil {
			where := st.File()
			if st.Keychain() {
				where = "the keychain item " + codexKeychainService
			}
			log.Printf("codex: the refreshed sign-in didn't reach %s: %v", where, werr)
		}
	}
	return tok, accountID, nil
}

// CodexSignedInAccount is the ChatGPT account id in Codex's configured store.
func CodexSignedInAccount() string {
	b, _, err := readCodexLogin(codexHome(), false)
	if err != nil {
		return ""
	}
	var a codexAuth
	if json.Unmarshal(b, &a) != nil || a.AuthMode == "apikey" {
		return ""
	}
	return codexAccountID(a)
}

// codexAccountID is the ChatGPT account a sign-in's requests name.
func codexAccountID(a codexAuth) string {
	if a.Tokens.AccountID != "" {
		return a.Tokens.AccountID
	}
	return claimString(jwtClaims(a.Tokens.IDToken), "https://api.openai.com/auth", "chatgpt_account_id")
}

// Why a ChatGPT sign-in is refreshed, in the words codex-rs sends with
// its own refresh (refresh_reason, login/src/oauth/client.rs).
const (
	codexRefreshExpiry    = "proactive_expiry"      // its access token is about to run out
	codexRefreshScheduled = "scheduled"             // not refreshed for keepAliveEvery
	codexRefreshRecovery  = "unauthorized_recovery" // the backend called its token expired
	codexRefreshForced    = "forced"                // asked for: an import, a check
)

type refreshReasonKey struct{}

// refreshingFor has a forced refresh made under ctx say why it is made,
// when it is more than "forced" (the keep-alive's "scheduled").
func refreshingFor(ctx context.Context, reason string) context.Context {
	return context.WithValue(ctx, refreshReasonKey{}, reason)
}

// forcedReason is why ctx forces a refresh: what refreshingFor said, else
// "forced".
func forcedReason(ctx context.Context) string {
	if r, _ := ctx.Value(refreshReasonKey{}).(string); r != "" {
		return r
	}
	return codexRefreshForced
}

// codexRefresh renews the tokens of an auth.json-shaped sign-in in place,
// every other field left as it was, and returns the new access token.
// It is asked as codex-rs asks it (request_chatgpt_token_refresh): a JSON
// body of client_id, grant_type, refresh_token and refresh_reason, with
// no scope (a refresh keeps the scopes granted), and Codex's originator
// and User-Agent.
// sameRefreshToken says the sign-in b still holds refresh, the refresh
// token a refresh started from.
func sameRefreshToken(b []byte, refresh string) bool {
	var a codexAuth
	return json.Unmarshal(b, &a) == nil && refresh != "" && a.Tokens.RefreshToken == refresh
}

func codexRefresh(ctx context.Context, raw map[string]any, reason string) (string, error) {
	toks, _ := raw["tokens"].(map[string]any)
	if toks == nil {
		toks = map[string]any{}
	}
	refresh, _ := toks["refresh_token"].(string)
	// Once sent, a refresh is waited for even when whoever asked gives up
	// (a request the agent cancelled, a usage read's or the keep-alive's
	// deadline): OpenAI rotates the refresh token as it answers, and an
	// answer dropped leaves magpie holding the spent one, which the next
	// refresh is refused for (refresh_token_reused). The account then
	// read as signed out while its access token still served (willz on
	// Discord).
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"client_id": codexClientID, "grant_type": "refresh_token",
		"refresh_token": refresh, "refresh_reason": reason})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexTokenURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	codexClientHeaders(req.Header, codexVersion())
	res, err := Keyed(http.DefaultClient).Do(req)
	if err != nil {
		return "", errors.New("Codex token refresh: " + err.Error())
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var fresh struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if res.StatusCode != 200 || json.Unmarshal(b, &fresh) != nil || fresh.AccessToken == "" {
		err := refreshFailed(res.StatusCode, "Codex", "Codex is signed out (token refresh failed); sign in to this account again")
		if res.StatusCode != 200 && codexRefreshGone(res.StatusCode, b) {
			// refused for good, by Codex's own rule (#4308)
			err = codexRefreshGoneError{Err: err}
		}
		return "", err
	}
	toks["access_token"] = fresh.AccessToken
	if fresh.IDToken != "" {
		toks["id_token"] = fresh.IDToken
	}
	if fresh.RefreshToken != "" {
		toks["refresh_token"] = fresh.RefreshToken
	}
	raw["tokens"] = toks
	raw["last_refresh"] = time.Now().UTC().Format(time.RFC3339Nano)
	return fresh.AccessToken, nil
}
