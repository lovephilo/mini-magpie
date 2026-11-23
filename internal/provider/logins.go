package provider

// Magpie follows the ChatGPT account signed in to Codex and remembers other
// accounts so the user can switch between them. A switch moves the chosen
// credentials into Codex's store and saves the credentials they replace.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/codexcat"
	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/filelock"
	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/lastgood"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/steady"
)

// Login is a remembered subscription account, without its secrets.
type Login struct {
	Agent  string    `json:"agent"`
	User   string    `json:"user"`
	Plan   string    `json:"plan,omitempty"`
	Seen   time.Time `json:"seen"`
	Active bool      `json:"active"` // the agent is signed in to this one now
	On     bool      `json:"on"`     // in use: the active one, or next in line
	// Lapsed says the vendor refused to refresh a saved account's sign-in:
	// it has to be signed in again before it can be used.
	Lapsed string `json:"lapsed,omitempty"`
	// Until is when the account's paid plan ends, as its sign-in says (a
	// ChatGPT one's chatgpt_subscription_active_until, codexUntil): nil
	// when it doesn't, or names a time gone by.
	Until *time.Time `json:"until,omitempty"`
	// Own is the agent's own sign-in, which magpie only reads: removed, it
	// is hidden rather than deleted (side_logins.go).
	Own bool `json:"own,omitempty"`
	// Paused is the account the agent is signed in to, passed over by the
	// gateway while another is on (savedLogin.Paused).
	Paused bool `json:"paused,omitempty"`
	// Returns is the account magpie signed the agent out of when it was
	// spent, and signs it back in to once it has room again (#408).
	Returns bool `json:"returns,omitempty"`
	// AccessOnly is a ChatGPT account kept access token only
	// (codex_access_only.go): magpie never renews its sign-in, nor signs
	// Codex in to it.
	AccessOnly bool `json:"accessOnly,omitempty"`

	// home is the other Codex folder a ChatGPT account is signed in to
	// in, Codex's own there (codexHomeLogins): not one to switch ~/.codex to.
	home string
}

type savedLogin struct {
	// ID is the account's stable id (#905): set once it is written, and
	// kept as it is when the account is renamed or its plan changes — a
	// gateway key held to accounts names it by this, not by a name that
	// moves. Until the logins are next written, one made of the name
	// stands in, so an entry made before stands.
	ID string `json:"id,omitempty"`
	// Order is the user-arranged routing order within this agent. Zero keeps
	// the original alphabetical order for accounts not arranged yet.
	Order int       `json:"order,omitempty"`
	Agent string    `json:"agent"`
	User  string    `json:"user"`
	Plan  string    `json:"plan,omitempty"`
	Seen  time.Time `json:"seen"`
	// On puts the account in use beside the one the agent is signed in to:
	// requests go to it when that one is out of quota (see logins_on.go).
	On   bool            `json:"on,omitempty"`
	Auth json.RawMessage `json:"auth"`
	// Home is a separate Codex directory or a plugin's account key.
	Home  string `json:"home,omitempty"`
	First bool   `json:"first,omitempty"`
	// Renewed records the last refresh. Lapsed and Refused record a failed
	// or revoked ChatGPT sign-in and the credential it applies to.
	Renewed time.Time `json:"renewed,omitzero"`
	Lapsed  string    `json:"lapsed,omitempty"`
	Refused string    `json:"refused,omitempty"`
	// AccessOnly keeps a ChatGPT account access token only: its sign-in
	// is never refreshed, which would sign out the place it came from
	// (codex_access_only.go).
	AccessOnly bool `json:"accessOnly,omitempty"`
	// Hidden is the agent's own sign-in removed in magpie, with the mark
	// of the sign-in it was (side_logins.go): it is listed and tried no
	// more until the agent signs in anew. The agent's files stay as they are.
	Hidden string `json:"hidden,omitempty"`
	// Paused is set on the account the agent is signed in to when the user
	// paused it in magpie (#263): the gateway passes over it while another
	// of the agent's accounts is on, the agent staying signed in to it.
	Paused bool `json:"paused,omitempty"`

	// Legacy account metadata is kept when a ChatGPT update rewrites the
	// shared file. It does not make those accounts available as providers.
	AccessSKU string          `json:"accessSku,omitempty"`
	Profile   json.RawMessage `json:"profile,omitempty"`
	Project   string          `json:"project,omitempty"`
	Held      bool            `json:"held,omitempty"`
	HeldAs    string          `json:"heldAs,omitempty"`
}

var (
	// loginsMu is held for every read of logins.json a change is made
	// from, and the write: in this magpie, and across magpies (#1674), so
	// a refresh the gateway writes is never written back over with what a
	// magpie run from a terminal read before it. Taken, it has logins.json
	// read afresh.
	loginsMu = filelock.Mutex{
		Path:   func() string { return loginsPath() + ".lock" },
		Locked: func() { filememo.Look(loginsPath()) },
	}
	// loginsSeenAt is when rememberLogins last looked at the agents'
	// sign-ins (UnixNano), 0 for not since this magpie started or since
	// a change made the next look due at once. It is read without
	// loginsMu, so a look not yet due takes no lock (#1665).
	loginsSeenAt atomic.Int64
)

// loginsLookDue says the 30 seconds since the last look are up.
func loginsLookDue() bool {
	at := loginsSeenAt.Load()
	return at == 0 || time.Since(time.Unix(0, at)) >= 30*time.Second
}

// loginID is the account's stable id (#905): the one saved with it, or a
// stand-in made of its name until the logins are next written — set then,
// and kept through renames.
func loginID(l savedLogin) string {
	if l.ID != "" {
		return l.ID
	}
	sum := sha256.Sum256([]byte("magpie login\n" + l.Agent + "\n" + accountKey(l.User)))
	return hex.EncodeToString(sum[:8])
}

// LoginID is the stable id of an agent's account known by its name
// (#905): the login's, kept through renames, or one made of the name
// for an account whose logins haven't been written since — and for an
// agent that keeps its accounts elsewhere, made of the name always.
func LoginID(agent, user string) string {
	for _, l := range readLogins() {
		if l.Agent == agent && accountKey(l.User) == accountKey(user) {
			return loginID(l)
		}
	}
	return loginID(savedLogin{Agent: agent, User: user})
}

func loginsPath() string { return appdir.Join(filepath.Dir(Path()), "logins.json") }

// lastLogins is the accounts last read from logins.json: a read that fails
// (a file half there, one magpie can't open for a moment) is them, not no
// accounts, which the next change of an account would write back over
// every account. loginsKnown is whether there are any such, read or
// written by this magpie.
var (
	lastLoginsMu sync.Mutex
	lastLogins   []savedLogin
	loginsKnown  bool
)

// parseLogins is logins.json's accounts.
func parseLogins(b []byte) ([]savedLogin, error) {
	var out []savedLogin
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return nameAlike(dedupeLogins(out)), nil
}

// validLogins is logins.json's contents read as accounts: valid JSON can
// still have field types they don't take.
func validLogins(b []byte) bool {
	var ls []savedLogin
	return json.Unmarshal(b, &ls) == nil
}

func readLogins() []savedLogin {
	loginsCopied.Add(1)
	return slices.Clone(sharedLogins()) // callers change theirs
}

// loginsCopied counts readLogins' copies, for a test.
var loginsCopied atomic.Int64

// sharedLogins is readLogins without the caller's own copy: the accounts
// as kept, read only. A page's state lists a dozen agents' accounts, and
// a copy of the whole list for each was 61 MB of what twenty window polls
// allocated.
func sharedLogins() []savedLogin {
	if settings.AccountDiscoveryOff() {
		return nil
	}
	// parsed once until the file changes: a state of the page asks for it
	// dozens of times (every agent's drift and models), and with the
	// accounts' credentials in it the file is large — a Save of a profile
	// waited seconds on it
	ls, err := filememo.Read("logins", loginsPath(), parseLogins)
	lastLoginsMu.Lock()
	defer lastLoginsMu.Unlock()
	switch {
	case err == nil:
		lastLogins, loginsKnown = ls, true
	case errors.Is(err, fs.ErrNotExist):
		lastLogins, loginsKnown = nil, true
	case loginsKnown:
		log.Printf("logins.json: %v; the accounts read before are kept", err)
		ls = lastLogins
	default:
		// magpie just started on a file that doesn't read (all zero after
		// a crash, #1505): the accounts are its last good generation's
		ls = nil
		if b, ferr := lastgood.Fallback(loginsPath(), unreadBytes(loginsPath()), validLogins); ferr == nil {
			ls, _ = parseLogins(b)
			lastLogins, loginsKnown = ls, true
		} else {
			log.Printf("logins.json: %v; %v", err, ferr)
		}
	}
	return slices.Clip(ls) // an append makes the caller's own
}

// unreadBytes are a file's bytes, nil when it can't be read: for the log
// to say what was wrong with it.
func unreadBytes(path string) []byte {
	b, _ := os.ReadFile(path)
	return b
}

func writeLogins(ls []savedLogin) error { return writeLoginsTold(ls, true) }

// writeLoginsTold writes the accounts, and with tell has every catalog
// built anew (Changed). Without it the write moved only when accounts
// were last seen, which nothing built from the accounts reads: told, an
// idle magpie built every catalog again each seenEvery, ~42 MB for dsh's
// round alone. A reader still finds the file's new time and size.
func writeLoginsTold(ls []savedLogin, tell bool) error {
	if settings.AccountDiscoveryOff() {
		return errAccountDiscoveryOff
	}
	// every account gets its stable id before it is written (#905): the
	// one it has, or the stand-in made of its name, there to stay
	for i := range ls {
		ls[i].ID = loginID(ls[i])
	}
	sortLogins(ls)
	b, err := json.MarshalIndent(ls, "", "  ")
	if err != nil {
		return err
	}
	if tell {
		defer Changed() // an account added, switched or gone: All builds anew
	}
	beforeLoginsWrite()
	b = append(b, '\n')
	if fileHolds(loginsPath(), b, 0o600) {
		// the bytes are on the disk already (#6289): no new generation, no
		// new mtime, and what filememo parsed stays
		lastLoginsMu.Lock()
		lastLogins, loginsKnown = slices.Clone(ls), true
		lastLoginsMu.Unlock()
		return nil
	}
	// the file there now is kept first: as its last good generation, or
	// copied aside when it doesn't read, never written over unkept
	if err := lastgood.Keep(loginsPath(), validLogins, 0o600); err != nil {
		return err
	}
	write := writePrivate
	if !tell {
		write = writePrivateQuiet
	}
	if err := write(loginsPath(), b); err != nil {
		return err
	}
	lastLoginsMu.Lock()
	lastLogins, loginsKnown = slices.Clone(ls), true
	lastLoginsMu.Unlock()
	return nil
}

// beforeLoginsWrite is called as logins.json is about to be written: for a
// test to have another magpie write it then.
var beforeLoginsWrite = func() {}

// sortLogins puts accounts in the order logins.json keeps them: by agent,
// then the order the user gave, then by name.
func sortLogins(ls []savedLogin) {
	sort.SliceStable(ls, func(i, j int) bool {
		if ls[i].Agent != ls[j].Agent {
			return ls[i].Agent < ls[j].Agent
		}
		if ls[i].Order != ls[j].Order {
			if ls[i].Order == 0 {
				return false
			}
			if ls[j].Order == 0 {
				return true
			}
			return ls[i].Order < ls[j].Order
		}
		return strings.ToLower(ls[i].User) < strings.ToLower(ls[j].User)
	})
}

// writePrivate replaces a file readable by the user alone, atomically, so
// an agent reading it at that moment sees either version, never half; the
// new one is on the disk before it is renamed over the old (#1505).
func writePrivate(path string, b []byte) error {
	if fileHolds(path, b, 0o600) { // the file has these bytes (#6289): nothing moves
		return nil
	}
	defer filememo.Forget() // read again, where a request holds it
	return writePrivateQuiet(path, b)
}

// writePrivateQuiet is writePrivate with nothing read forgotten: a
// request holding the file reads the old bytes for up to a second.
func writePrivateQuiet(path string, b []byte) error {
	if fileHolds(path, b, 0o600) {
		return nil
	}
	path, err := edit.Target(path) // a symlink stays, its target written
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return steady.WriteFile(path, b, 0o600)
}

// fileHolds reports whether path is a file of exactly b, with the mode
// the write would give it. A read that fails is "no": it is written.
// writeChanged is steady.WriteFile for a file that is left alone, mtime
// and all, when it already holds b (#6289).
func writeChanged(path string, b []byte, perm os.FileMode) error {
	if fileHolds(path, b, perm) {
		return nil
	}
	return steady.WriteFile(path, b, perm)
}

func fileHolds(path string, b []byte, perm os.FileMode) bool {
	path, err := edit.Target(path)
	if err != nil {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != int64(len(b)) {
		return false
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != perm {
		return false
	}
	old, err := os.ReadFile(path)
	return err == nil && bytes.Equal(old, b)
}

func upsertLogin(ls []savedLogin, l savedLogin) []savedLogin {
	l.User = codexName(ls, l)
	for i := range ls {
		if sameLogin(ls[i], l) {
			// so does a revoked sign-in's mark (signin_revoked.go), while
			// the credential is the same: a sign-in anew or a refresh
			// clears it, as does a request it serves
			if l.Lapsed == "" && strings.HasPrefix(ls[i].Refused, revokedPrefix) && sameAuth(l.Auth, ls[i].Auth) && l.Home == ls[i].Home {
				l.Lapsed, l.Refused = ls[i].Lapsed, ls[i].Refused
			}
			l.On = l.On || ls[i].On
			l.Paused = l.Paused || ls[i].Paused
			l.Order = ls[i].Order
			ls[i] = l
			return ls
		}
	}
	return append(ls, l)
}

// dedupeLogins keeps one record per Codex account. Other subscriptions'
// stored sign-ins are carried through when Codex updates logins.json.
func dedupeLogins(ls []savedLogin) []savedLogin {
	out := make([]savedLogin, 0, len(ls))
	for _, l := range ls {
		if !BuiltinSubscription(l.Agent) {
			out = append(out, l)
			continue
		}
		found := -1
		for i := range out {
			if sameLogin(out[i], l) {
				found = i
				break
			}
		}
		if found < 0 {
			out = append(out, l)
			continue
		}
		// keep the one seen later, and if either is on or first, keep that too.
		previous := out[found]
		keep := previous
		if l.Seen.After(previous.Seen) {
			keep = l
		}
		keep.On = previous.On || l.On
		keep.Paused = previous.Paused || l.Paused
		keep.First = previous.First || l.First
		keep.Order = previous.Order
		if keep.Order == 0 {
			keep.Order = l.Order
		}
		out[found] = keep
	}
	return out
}

// sameLogin says whether two saved logins are one account. A Claude
// account is its email within an organization, a ChatGPT one its email
// within a workspace: one email can be a personal Plus or Max and a seat on
// a Team, two subscriptions side by side.
func sameLogin(a, b savedLogin) bool {
	if a.Agent != b.Agent {
		return false
	}
	var ea, oa, eb, ob string
	switch a.Agent {
	case "codex":
		ea, oa = codexWho(a.Auth)
		eb, ob = codexWho(b.Auth)
	}
	if ea != "" && eb != "" && oa != "" && ob != "" {
		return strings.EqualFold(ea, eb) && oa == ob
	}
	return strings.EqualFold(a.User, b.User)
}

// codexWho reads the email and workspace of a Codex auth.json. What it
// reads is the bytes' alone, so it is kept by them (authMemo): codexName
// asks it of every saved account for each one it compares, and every look
// at the signed-in account (liveLogin, from four loops at rest) asks it
// again, each a JSON parse and a JWT decode of the same few accounts.
func codexWho(auth json.RawMessage) (email, workspace string) {
	w := codexWhos.of(auth, func() [2]string {
		var a codexAuth
		if json.Unmarshal(auth, &a) != nil {
			return [2]string{}
		}
		id := jwtClaims(a.Tokens.IDToken)
		ws := a.Tokens.AccountID
		if ws == "" {
			ws = claimString(id, "https://api.openai.com/auth", "chatgpt_account_id")
		}
		return [2]string{claimString(id, "email"), ws}
	})
	return w[0], w[1]
}

var codexWhos authMemo[[2]string]

// authMemo keeps what is read from a credential's bytes, by those bytes:
// a few accounts' worth, emptied when it reaches authMemoMax, so a token
// renewed every hour leaves nothing behind for long. The lookup by the
// bytes makes no string, so a hit allocates nothing.
type authMemo[T any] struct {
	sync.Mutex
	m map[string]T
}

const authMemoMax = 64

func (c *authMemo[T]) of(b []byte, read func() T) T {
	c.Lock()
	v, ok := c.m[string(b)]
	c.Unlock()
	if ok {
		return v
	}
	v = read()
	c.Lock()
	if c.m == nil || len(c.m) >= authMemoMax {
		c.m = make(map[string]T)
	}
	c.m[string(b)] = v
	c.Unlock()
	return v
}

// codexName is the name a Codex account goes by among the saved ones ls:
// codexUser's, unless another account goes by that already — two seats of
// one email in two Team workspaces read alike — and then the one it was
// saved under, or for a new one the name with its workspace after it.
// Every account is told by its name (switched to, refreshed, removed), and
// two by one name were taken as one: removing the one not in use signed
// Codex out of the other, as the last account, and a refresh of one was
// written over the other's credentials (vincentzhang on Discord).
func codexName(ls []savedLogin, l savedLogin) string {
	if l.Agent != "codex" {
		return l.User
	}
	taken := func(user string) bool {
		return slices.ContainsFunc(ls, func(x savedLogin) bool {
			return x.Agent == "codex" && strings.EqualFold(x.User, user) && !sameLogin(x, l)
		})
	}
	for _, x := range ls {
		// told apart once, it keeps that name; else it takes a new plan's
		if x.Agent == "codex" && sameLogin(x, l) && (taken(l.User) || strings.HasPrefix(strings.ToLower(x.User), strings.ToLower(l.User)+" · ")) {
			return x.User
		}
	}
	if !taken(l.User) {
		return l.User
	}
	_, ws := codexWho(l.Auth)
	if len(ws) > 8 {
		ws = ws[:8]
	}
	name := l.User
	if ws != "" {
		name += " · " + ws
	}
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s · %s (%d)", l.User, ws, n)
	}
	return name
}

// nameAlike gives each Codex account in ls a name of its own (codexName),
// the first by a name keeping it: two saved by one name before are told
// apart from the next write on.
func nameAlike(ls []savedLogin) []savedLogin {
	for i := range ls {
		if ls[i].Agent == "codex" {
			ls[i].User = codexName(ls[:i], ls[i])
		}
	}
	return ls
}

// codexLiveName is the name the ChatGPT account Codex is signed in to
// (auth, as auth.json has it; user, codexUser's) goes by: the one it is
// saved under, which may not be codexUser's (codexName). Two seats of one
// email in two Team workspaces read alike by codexUser's, and everything
// that goes by the account's name — its allowance, its rests, its cap,
// the Routing page — took the one Codex is on for the other one (#1424).
func codexLiveName(user string, auth json.RawMessage) string {
	return codexName(readLogins(), savedLogin{Agent: "codex", User: user, Auth: auth})
}

// codexUser names a ChatGPT account from its ID token's claims: its email,
// and for a seat in a workspace the plan too, so it reads apart from a
// personal plan of the same email.
func codexUser(id map[string]any) string {
	email := claimString(id, "email")
	switch plan := claimString(id, "https://api.openai.com/auth", "chatgpt_plan_type"); plan {
	case "team", "business", "enterprise", "edu":
		if email != "" {
			return email + " · " + strings.ToUpper(plan[:1]) + plan[1:]
		}
	}
	return email
}

// codexAuthPath is Codex's sign-in, under its home (appdir.CodexHome).
func codexAuthPath() string { return filepath.Join(appdir.CodexHome(), "auth.json") }

// codexHome is the home of the active ChatGPT sign-in.
func codexHome() string { return filepath.Dir(codexAuthPath()) }

// CodexAPIKeySignedIn says Codex itself is signed in with an OpenAI
// API key rather than a ChatGPT account (auth.json's auth_mode): its
// sign-in is a key's, and spends no account a gateway key's list
// governs.
func CodexAPIKeySignedIn() bool {
	b, _, err := readCodexLogin(codexHome(), false)
	if err != nil {
		return false
	}
	var a codexAuth
	return json.Unmarshal(b, &a) == nil && a.AuthMode == "apikey"
}

// savedButSignedOut reports saved ChatGPT accounts awaiting an active sign-in.
func savedButSignedOut() []Exclusion {
	var users []string
	for _, l := range readLogins() {
		if l.Agent == "codex" {
			users = append(users, l.User)
		}
	}
	if len(users) == 0 {
		return nil
	}
	if _, ok := liveLogin("codex"); ok {
		return nil
	}
	n := "1 account is"
	if len(users) > 1 {
		n = fmt.Sprintf("%d accounts are", len(users))
	}
	_, _, err := readCodexLogin(codexHome(), false)
	return []Exclusion{{Agent: "codex", SignedOut: true, Users: users, Retry: codexKeychainUnread(err),
		Why: fmt.Sprintf("%s saved in magpie and available after an active ChatGPT sign-in. %s", n, codexSignedOutWhy())}}
}

// codexSignedOutWhy says why magpie sees no Codex sign-in: none where
// Codex's config.toml keeps it, or one kept where magpie couldn't read it
// (#2312, #2367, Dony2050), and what to do.
func codexSignedOutWhy() string {
	_, _, err := readCodexLogin(codexHome(), false)
	var se *codexStoreError
	if !errors.As(err, &se) {
		where := codexAuthPath()
		if s, serr := readCodexStoreSetting(codexHome()); serr == nil && s.keychainItem() {
			where = fmt.Sprintf("the keychain item %q for %s", codexKeychainService, codexHome())
			if s.Mode == "auto" {
				where += " nor " + codexAuthPath()
			}
		}
		return fmt.Sprintf("ChatGPT isn't signed in here (nothing in %s). Sign in to ChatGPT in Magpie.", where)
	}
	switch {
	case se.Setting.Mode == "ephemeral":
		return se.Error() + ". Set cli_auth_credentials_store = \"file\" there and sign in to ChatGPT in Magpie."
	case se.Cause != nil:
		return se.Error() + ". Allow magpie when macOS asks for the keychain (\"Always Allow\" lets /usr/bin/security read that item from then on, so macOS stops asking each time Codex changes it), or set cli_auth_credentials_store = \"file\" there and sign in to ChatGPT in Magpie."
	}
	return se.Error() + fmt.Sprintf(": here it reads only %s. Set cli_auth_credentials_store = \"file\" there and sign in to ChatGPT in Magpie.", codexAuthPath())
}

// liveLogin reads the account an agent is signed in to now.
func liveLogin(agent string) (savedLogin, bool) {
	if settings.AccountDiscoveryOff() {
		return savedLogin{}, false
	}
	switch agent {
	case "codex":
		return codexLoginIn(codexHome())

	}
	return savedLogin{}, false
}

// CodexSignInPlan is the plan of the ChatGPT account this machine's Codex
// is signed in to, as its ID token's chatgpt_plan_type names it ("free",
// "plus", "pro" …), "" when Codex isn't signed in or it can't be read.
// Codex's auto-review follows the session on a Free plan by default
// (codexcat.AutoReviewModel).
func CodexSignInPlan() string {
	l, _ := liveLogin("codex")
	return l.Plan
}

func init() { codexcat.SetSignInPlan(CodexSignInPlan) }

// codexLoginIn is the ChatGPT account Codex is signed in to in its folder
// home, as Codex keeps it there (auth.json, or the keychain item named by
// the folder).
func codexLoginIn(home string) (savedLogin, bool) {
	b, _, err := readCodexLogin(home, false)
	if err != nil {
		return savedLogin{}, false
	}
	// read once for the bytes, as codexWho is: liveLogin is asked from
	// four loops at rest, each a parse and a JWT decode of one auth.json
	w := codexLogins.of(b, func() [2]string {
		var a codexAuth
		if json.Unmarshal(b, &a) != nil || a.Tokens.AccessToken == "" || a.AuthMode == "apikey" {
			return [2]string{}
		}
		id := jwtClaims(a.Tokens.IDToken)
		user := codexUser(id)
		if user == "" {
			user = a.Tokens.AccountID
		}
		return [2]string{user, claimString(id, "https://api.openai.com/auth", "chatgpt_plan_type")}
	})
	user := w[0]
	if user == "" {
		return savedLogin{}, false
	}
	l := savedLogin{Agent: "codex", User: user, Plan: w[1], Auth: json.RawMessage(bytes.TrimSpace(b))}
	l.User = codexLiveName(user, l.Auth)
	return l, true
}

var codexLogins authMemo[[2]string]

// codexOtherHomes are the user's Codex folders but the one magpie and
// Codex run with (appdir.CodexHomes): one ChatGPT account each, Codex run
// in it with CODEX_HOME set.
func codexOtherHomes() []string { return appdir.CodexHomes()[1:] }

// codexHomeLogins are the accounts Codex is signed in to in the user's
// other Codex folders, each with its folder as Home: one Codex keeps
// signed in itself, as it does the one in ~/.codex. The one ~/.codex is
// signed in to is that one's, wherever else it is too, and an account in
// two other folders is the first's. A folder's sign-in the user removed
// from magpie is passed over (codexSetAside); with that record unreadable,
// which ones were removed is unknown, and none is read this time.
func codexHomeLogins(live savedLogin, haveLive bool) []savedLogin {
	aside, err := readCodexAside()
	if err != nil {
		return nil
	}
	var out []savedLogin
	for _, home := range codexOtherHomes() {
		l, ok := codexLoginIn(home)
		if !ok || haveLive && sameLogin(live, l) || slices.ContainsFunc(out, func(o savedLogin) bool { return sameLogin(o, l) }) {
			continue
		}
		l.Home = home
		if codexSetAside(l, aside) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// codexHeldIn is the other Codex folder the saved account l is signed in
// to now, as rememberLogins recorded it in Home: the same login, or the
// same refresh token. "" when it is in none.
func codexHeldIn(l savedLogin) string {
	if l.Agent != "codex" || l.Home == "" {
		return ""
	}
	in, ok := codexLoginIn(l.Home)
	if !ok {
		return ""
	}
	if sameLogin(in, l) || sameRefresh(in.Auth, l.Auth) {
		return l.Home
	}
	return ""
}

// codexWorkspacesApart says two Codex auth.json are for two workspaces,
// each known: one sign-in, its refresh token the same, can be routed to
// either (the Codex app's workspace switch), and is two accounts then.
func codexWorkspacesApart(x, y json.RawMessage) bool {
	_, a := codexWho(x)
	_, b := codexWho(y)
	return a != "" && b != "" && a != b
}

// sameRefresh says two Codex auth.json hold one refresh token.
func sameRefresh(x, y json.RawMessage) bool {
	var a, b codexAuth
	return json.Unmarshal(x, &a) == nil && json.Unmarshal(y, &b) == nil &&
		a.Tokens.RefreshToken != "" && a.Tokens.RefreshToken == b.Tokens.RefreshToken
}

// rememberLogins records the ChatGPT sign-ins found in Codex's folders.
// The active account's copy is a bookmark for switching accounts.
// accountRemoved: the user removed the agent's account from magpie, which
// then neither saves its sign-ins nor keeps them renewed.
func accountRemoved(agent string) bool {
	return slices.ContainsFunc(storedFile().Providers, func(p Provider) bool { return p.ID == agent && p.Hidden })
}

func rememberLogins(force bool) {
	if settings.AccountDiscoveryOff() {
		return
	}
	// the time first, and the lock only for a look that is due: taken
	// first, every ask (each list of accounts, each page's read) made and
	// locked logins.json.lock, ~370 times in a start's first 25s on
	// Windows, where an antivirus' filter driver works on each (#1665)
	if !force && !loginsLookDue() {
		return
	}
	loginsMu.Lock()
	defer loginsMu.Unlock()
	// another ask may have looked while this one waited for the lock
	if !force && !loginsLookDue() {
		return
	}
	loginsSeenAt.Store(time.Now().UnixNano())
	if accountRemoved("codex") {
		return
	}
	live, ok := liveLogin("codex")
	seen := codexHomeLogins(live, ok)
	if ok {
		seen = append(seen, live)
	}
	if len(seen) == 0 {
		return
	}
	was := readLogins()
	ls := slices.Clone(was)
	now := time.Now().UTC().Truncate(time.Second)
	for _, l := range seen {
		l.Seen = now
		ls = upsertLogin(ls, l)
	}
	// every magpie run from a terminal is a new process, which the 30
	// seconds above don't hold for: one that would only move Seen on, and
	// that recently, writes nothing (#1674)
	if !onlySeenMoved(was, ls, now) {
		_ = writeLoginsTold(ls, !sameButSeen(was, ls))
	}
}

// seenEvery is how often an account still signed in has the time it was
// last seen written, when nothing else of it changed.
const seenEvery = 10 * time.Minute

// onlySeenMoved says next is was with nothing changed but the times
// accounts were last seen, each of them less than seenEvery before now.
func onlySeenMoved(was, next []savedLogin, now time.Time) bool {
	return seenApart(was, next, func(a, b time.Time) bool {
		return !a.IsZero() && now.Sub(a) < seenEvery && !b.Before(a)
	})
}

// sameButSeen says that next differs from was in when accounts were last
// seen alone, however long ago.
func sameButSeen(was, next []savedLogin) bool {
	return seenApart(was, next, func(a, b time.Time) bool { return !a.IsZero() })
}

// seenApart says that next is was with Seen moved, each move one that
// let allows.
func seenApart(was, next []savedLogin, let func(was, next time.Time) bool) bool {
	if len(was) != len(next) {
		return false
	}
	norm := func(ls []savedLogin) []savedLogin {
		out := slices.Clone(ls)
		for i := range out {
			out[i].ID = loginID(out[i])
		}
		sortLogins(out)
		return out
	}
	a, b := norm(was), norm(next)
	for i := range b {
		if a[i].ID != b[i].ID {
			return false
		}
		if !b[i].Seen.Equal(a[i].Seen) {
			if !let(a[i].Seen, b[i].Seen) {
				return false
			}
			b[i].Seen = a[i].Seen
		}
	}
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(ja, jb)
}

// SignedOut says that p is a signed-in account whose every account in use
// (on, or the one the agent is signed in to) has had its sign-in refused:
// listed, so it can be signed in again, but not "signed in". It is what
// the app's Providers row says as "{user} is signed out", for magpie
// providers and the TUI to say the same (LeeHom on Discord: Claude Code
// listed on two lapsed accounts).
func (p Provider) SignedOut() bool {
	if p.Account == nil {
		return false
	}
	ls := Logins(p.Account.Agent)
	if _, ok := PluginOf(p.ID); ok && p.IsPlugin() {
		ls = Logins(p.ID)
	}
	n := 0
	for _, l := range ls {
		if !l.On && !l.Active {
			continue
		}
		if l.Lapsed == "" {
			return false
		}
		n++
	}
	return n > 0
}

// ManagesLogins reports whether agent names ChatGPT or an installed plugin's accounts.
func ManagesLogins(agent string) bool {
	if BuiltinSubscription(agent) {
		return true
	}
	_, ok := pluginOfAgent(agent)
	return ok
}

// Logins lists ChatGPT or plugin accounts ("" for all subscriptions),
// with the active account flagged. A request lists each subscription once.
// The caller gets its own copy.
func Logins(agent string) []Login {
	return slices.Clone(heldOf("logins\x00"+agent, func() []Login { return loginsNow(agent) }))
}

// loginsRuns counts the lists Logins made (a test reads it).
var loginsRuns atomic.Int64

func loginsNow(agent string) []Login {
	loginsRuns.Add(1)
	if settings.AccountDiscoveryOff() {
		return nil
	}
	if agent == "" {
		return append(codexLoginList(), allPluginLogins()...)
	}
	if pp, ok := pluginOfAgent(agent); ok {
		return pluginLoginList(pp)
	}
	if BuiltinSubscription(agent) {
		return codexLoginList()
	}
	return nil
}

func codexLoginList() []Login {
	rememberLogins(false)
	loginsMu.Lock()
	defer loginsMu.Unlock()
	live, signedIn := liveLogin("codex")
	ls := readLogins()
	var back string
	if signedIn && returnsToFirst("codex") {
		if r, ok := loginReturnOf("codex", live.User); ok {
			back = r.Back
		}
	}
	var out []Login
	for _, l := range ls {
		if l.Agent != "codex" {
			continue
		}
		using := signedIn && strings.EqualFold(live.User, l.User)
		lg := Login{Agent: l.Agent, User: l.User, Plan: l.Plan, Seen: l.Seen, Active: using, On: using || l.On,
			Paused: using && pausedOwn(ls, l.Agent, l.User)}
		auth := l.Auth
		if using {
			auth = live.Auth
			lg.Lapsed = revokedLapse(l)
		} else {
			lg.home, lg.Lapsed = l.Home, l.Lapsed
			if home := codexHeldIn(l); home != "" {
				if in, ok := codexLoginIn(home); ok {
					auth = in.Auth
				}
			}
			if l.AccessOnly {
				lg.AccessOnly = true
				if lg.Lapsed == "" && accessOnlyExpired(l.Auth, time.Now()) {
					lg.Lapsed = accessOnlyLapse(l.User)
				}
			}
			lg.Returns = l.On && strings.EqualFold(back, l.User)
		}
		lg.Until = codexUntil(auth, time.Now())
		out = append(out, lg)
	}
	return out
}

// allPluginLogins keeps moved subscriptions in their established order.
func allPluginLogins() []Login {
	pps := plugin.Cached()
	byPlugin := map[string][]Login{}
	for _, pp := range pps {
		for _, l := range pluginLoginList(pp) {
			l.Agent = PluginID(pp.ID)
			byPlugin[pp.ID] = append(byPlugin[pp.ID], l)
		}
	}
	var out []Login
	for _, pp := range pps {
		out = append(out, byPlugin[pp.ID]...)
		delete(byPlugin, pp.ID)
	}
	return out
}

// InUseLogin is the account of an agent's the gateway goes to first: the
// one the agent is signed in to, unless it is paused or has used its
// allowance up — then the next one on that still has room — else the first
// other one on; "" when the agent has none.
// Kept signed in to one of the user's choosing, it is the first in the
// order that is in use.
func InUseLogin(agent string) string {
	return inUseLogin(agent, loginRoom(agent))
}

// FirstLogin is the account of an agent's first in the gateway's order,
// as InUseLogin, by the order alone: the one the agent is signed in to
// unless it is paused, else the first other one on; kept signed in to one
// of the user's choosing, the first on in the order (#1957). An account
// spent is still named, so a list that names it isn't rewritten each time
// an allowance is read. "" when the agent has none, or is none whose
// own sign-in is paused for its others.
func FirstLogin(agent string) string {
	if !BuiltinSubscription(agent) {
		return ""
	}
	return inUseLogin(agent, nil)
}

func inUseLogin(agent string, room func(user string) (known, spent bool)) string {
	ls := Logins(agent)
	if keptAs(agent) != "" {
		for _, l := range ls {
			if (l.Active || l.On) && !l.Paused && l.Lapsed == "" {
				return l.User
			}
		}
	}
	return inUseOf(ls, room)
}

func inUseOf(ls []Login, room func(user string) (known, spent bool)) string {
	for _, l := range ls {
		if l.Active && !l.Paused {
			// The account Codex is signed in to leads, but magpie moves
			// the sign-in only every few minutes (SwitchWhenSpent, and for
			// the agents it signs in at all), while the gateway moves its
			// requests as soon as an account is spent. So the one in use can
			// still be spent here; the menu bar watching it would show an
			// allowance already gone. When the account the agent is on has
			// used up, and another is on with room, the gateway goes to that
			// one, so report it. An allowance not known is never taken for
			// spent, so a single account or a read that failed is left as it
			// was. room is nil where the caller has no allowances to weigh.
			if room != nil {
				if known, spent := room(l.User); known && spent {
					if next, ok := nextWithRoom(ls, l.User, room); ok {
						return next
					}
				}
			}
			return l.User
		}
	}
	for _, l := range ls {
		if l.On && !l.Paused {
			return l.User
		}
	}
	return ""
}

// nextWithRoom is the account inUseOf moves to when the one in use is spent:
// the first other one the gateway could take a request to — on, not paused,
// not lapsed — whose allowance is known and not spent, the spares NextLogin
// picks among. ok is false when none has room, and the account in use is
// kept.
func nextWithRoom(ls []Login, spent string, room func(user string) (known, spent bool)) (string, bool) {
	for _, l := range ls {
		if !l.On || l.Paused || l.Lapsed != "" || strings.EqualFold(l.User, spent) {
			continue
		}
		if known, used := room(l.User); known && !used {
			return l.User, true
		}
	}
	return "", false
}

// loginRoom weighs an account against the share the gateway counts it spent
// at (loginSwitching, the same SpentShareOf its routing). It reads the
// allowances the gateway routes by, so the account reported as in use and
// the one the gateway sends to agree on which is out (#209), and the menu
// bar's "account in use" card follows the gateway rather than the sign-in
// that lags behind it.
func loginRoom(agent string) func(user string) (known, spent bool) {
	al := Allowances(agent)
	share, _ := loginSwitching(agent)
	now := time.Now()
	return func(user string) (bool, bool) {
		a, ok := al[user]
		if !ok {
			return false, false // not read yet: unknown, never taken for spent
		}
		// The account-wide windows (For's "" model), as the gateway's
		// usedPast does; a window whose reset passed is empty again there.
		used, _ := a.For("", now)
		return true, used >= share
	}
}

// SwitchLogin signs an agent in to a remembered account.
func SwitchLogin(agent, user string) error {
	if settings.AccountDiscoveryOff() {
		return errAccountDiscoveryOff
	}
	// the user's own choice: magpie doesn't sign the agent back in to the
	// account it moved it off
	if BuiltinSubscription(agent) {
		setLoginReturn(agent, loginReturn{})
	}
	if err := switchLogin(agent, user); err != nil {
		return err
	}
	servedMoved()
	return nil
}

func switchLogin(agent, user string) error {
	if pp, ok := pluginOfAgent(agent); ok {
		return switchPluginLogin(pp, user)
	}
	if !BuiltinSubscription(agent) {
		return fmt.Errorf("%q does not support account management", agent)
	}
	return switchCodexLogin(user)
}

// switchCodexLogin puts a saved ChatGPT account into Codex's credential store.
func switchCodexLogin(user string) error {
	// The saved account and Codex's current sign-in must not be refreshed
	// while their tokens move between stores.
	savedTokenMu.Lock()
	defer savedTokenMu.Unlock()
	codexMu.Lock()
	defer codexMu.Unlock()
	loginsMu.Lock()
	defer loginsMu.Unlock()
	ls := readLogins()
	var target *savedLogin
	for i := range ls {
		if ls[i].Agent == "codex" && strings.EqualFold(ls[i].User, user) {
			target = &ls[i]
		}
	}
	if target == nil {
		return fmt.Errorf("no saved codex account %q", user)
	}
	if home := codexHeldIn(*target); home != "" {
		return fmt.Errorf("%s is signed in to Codex in %s: run Codex there (CODEX_HOME=%s codex) to use it, or turn it on for magpie's requests", target.User, home, home)
	}
	if target.AccessOnly {
		return fmt.Errorf(errCodexAccessOnlySwitch, target.User)
	}
	want := *target
	forgetCodexKeychain()
	if live, ok := liveLogin("codex"); ok {
		if strings.EqualFold(live.User, want.User) {
			return nil
		}
		live.Seen = time.Now().UTC().Truncate(time.Second)
		ls = upsertLogin(ls, live)
		for i := range ls {
			if ls[i].Agent == "codex" && strings.EqualFold(ls[i].User, live.User) {
				ls[i].On, ls[i].Paused = want.On, false
			}
		}
		if err := writeLogins(ls); err != nil {
			return err
		}
	}
	if err := saveCodexLogin(codexHome(), want.Auth); err != nil {
		return err
	}
	loginsSeenAt.Store(0)
	forgetAccountCaches()
	return nil
}

// ForgetLogin removes one Codex or plugin account. If Codex is signed in
// to it, first switch to another saved account or sign Codex out.
func ForgetLogin(agent, user string) error {
	if settings.AccountDiscoveryOff() {
		return errAccountDiscoveryOff
	}
	if pp, ok := pluginOfAgent(agent); ok {
		return forgetPluginLogin(pp, user)
	}
	if !BuiltinSubscription(agent) {
		return fmt.Errorf("%q does not support account management", agent)
	}
	if next := nextOnForget(agent, user); next != "" {
		if err := SwitchLogin(agent, next); err != nil {
			return fmt.Errorf("%s is signed in to %s now, and signing it in to %s first failed, so %s is kept: %w", loginAgentName(agent), user, next, user, err)
		}
	}
	signedOut, err := forgetCodexLogin(user)
	if signedOut {
		ForgetAccounts()
	}
	return err
}

// nextOnForget is the account an agent is signed in to in place of user,
// which is being removed: "" when it isn't signed in to user, or has no
// other saved that it can be signed in to (switchable). The first other in
// the order that is on, else one whose sign-in still holds, else any other.
func nextOnForget(agent, user string) string {
	ls := Logins(agent)
	if !slices.ContainsFunc(ls, func(l Login) bool { return l.Active && strings.EqualFold(l.User, user) }) {
		return ""
	}
	ls = slices.DeleteFunc(ls, func(l Login) bool { return !switchable(l) })
	for _, fit := range []func(Login) bool{
		func(l Login) bool { return l.On && !l.Paused && l.Lapsed == "" },
		func(l Login) bool { return l.Lapsed == "" },
		func(Login) bool { return true },
	} {
		for _, l := range ls {
			if !strings.EqualFold(l.User, user) && fit(l) {
				return l.User
			}
		}
	}
	return ""
}

// switchable is an account magpie signs an agent in to by itself: not a
// Claude setup-token one, which Claude Code is switched to by the user
// alone (claude_token_env.go: its allowance can't be read, so magpie
// can't tell when to move off or back), nor a ChatGPT account Codex
// keeps in another folder (codexHeldIn).
func switchable(l Login) bool { return !l.AccessOnly && l.home == "" }

func forgetCodexLogin(user string) (signedOut bool, err error) {
	loginsMu.Lock()
	defer loginsMu.Unlock()
	ls := readLogins()
	if live, ok := liveLogin("codex"); ok && strings.EqualFold(live.User, user) {
		other := slices.ContainsFunc(ls, func(l savedLogin) bool {
			return l.Agent == "codex" && !strings.EqualFold(l.User, user) && codexHeldIn(l) == ""
		})
		if other {
			return false, &SignedInError{Agent: "codex", User: user}
		}
		if err := deleteCodexLogin(codexHome()); err != nil {
			return false, err
		}
		signedOut = true
	}
	out := ls[:0]
	found := false
	for _, l := range ls {
		if l.Agent != "codex" || !strings.EqualFold(l.User, user) {
			out = append(out, l)
			continue
		}
		found = true
		if home := codexHeldIn(l); home != "" {
			// Leave the other Codex folder's credential in place and record
			// that magpie should not discover it again.
			in, _ := codexLoginIn(home)
			if err := setCodexAside(home, in.Auth); err != nil {
				return false, fmt.Errorf("removing %s, signed in to Codex in %s: %w", l.User, home, err)
			}
		}
	}
	if !found {
		if signedOut {
			return true, nil
		}
		return false, fmt.Errorf("no saved codex account %q", user)
	}
	return signedOut, writeLogins(out)
}

// SignedInError is ForgetLogin's refusal of the account an agent is
// signed in to now while it has another: that one is signed in to first
// (its Use), and this one removed then. Only is Claude Code's last account
// it can be signed in to, which magpie keeps rather than sign Claude Code
// out. The GUI says it in the reader's language (codes signed_in and
// signed_in_only).
type SignedInError struct {
	Agent, User string
	Only        bool
}

func (e *SignedInError) Error() string {
	if e.Only {
		return fmt.Sprintf("%s is signed in to %s, the only account in magpie it can be signed in to, and magpie doesn't sign it out: add another account first, or sign out in %s itself, then remove this one", loginAgentName(e.Agent), e.User, loginAgentName(e.Agent))
	}
	return fmt.Sprintf("%s is signed in to %s now: sign it in to another of its accounts first (Use on that account), then remove this one", loginAgentName(e.Agent), e.User)
}

// loginAgentName is a switchable agent's name as its accounts list says it.
func loginAgentName(agent string) string {
	switch agent {
	case "codex":
		return "Codex"
	}
	return agent
}

// ForgetAccounts makes the next look at the accounts read them afresh, for
// a caller that changed a sign-in behind magpie's back (a test's home).
func ForgetAccounts() {
	loginsMu.Lock()
	loginsSeenAt.Store(0)
	loginsMu.Unlock()
	// an account asked for its list a moment ago is asked again: the
	// accounts read afresh may be others under the same id
	newFetches.Lock()
	clear(newFetches.m)
	newFetches.Unlock()
	forgetAccountCaches()
	// Codex's keychain item is asked again (#2367)
	forgetCodexKeychain()
	// the revoked sign-ins known are read from logins.json again
	resetRevoked()
}

// forgetAccountCaches makes the next look at the accounts read them afresh.
func forgetAccountCaches() {
	Changed() // the providers a request holds (All)
	subscriptionUsageCache.Lock()
	subscriptionUsageCache.at = time.Time{}
	subscriptionUsageCache.data = nil
	subscriptionUsageCache.Unlock()
}
