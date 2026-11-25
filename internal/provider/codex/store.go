package codex

// Codex's own sign-in, where Codex keeps it (#2367, #2312, Dony2050).
//
// Codex 0.162's config.toml says where (codex-rs/login/src/auth/storage.rs,
// codex-rs/config/src/types.rs): cli_auth_credentials_store "file" (the
// default) is auth.json in CODEX_HOME; "keyring" is the system keychain
// alone; "auto" is the keychain, else auth.json, read and saved in that
// order; "ephemeral" is Codex's memory. With [features]
// secret_auth_storage on (the default on Windows), keyring and auto mean
// Codex's encrypted auth storage instead of the keychain item.
//
// magpie reads and writes the keychain item on macOS only, through
// `security` as it does Claude Code's (readClaudeKeychainItem): the
// generic password of service "Codex Auth" and account
// "cli|<first 16 hex of SHA-256 of the canonical CODEX_HOME>", holding
// auth.json's JSON on one line. Elsewhere, and for the encrypted
// storage, the store is one magpie doesn't read: keyring reads as
// unknown, auto as auth.json, which is what Codex falls back to.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/proc"
)

const KeychainService = "Codex Auth"

// Keychain accesses the system keychain for Codex credential items.
type Keychain interface {
	Find(service, account string) ([]byte, error)
	Stat(service, account string) (string, error)
	Put(service, account string, secret []byte) error
	Remove(service, account string) error
}

var (
	ActiveKeychain Keychain = SecurityKeychain{}
	// KeychainHere enables the macOS keychain path (overridable in tests).
	KeychainHere = runtime.GOOS == "darwin"
	// SecretAuthStorageDefault mirrors Codex's cfg!(windows) default.
	SecretAuthStorageDefault = runtime.GOOS == "windows"
)

// KeychainWait bounds non-interactive `security` runs (Stat, Put, Remove).
var KeychainWait = 10 * time.Second

// KeychainAsk bounds interactive secret reads that may prompt the user.
var KeychainAsk = 2 * time.Minute

var (
	ErrKeychainRefused  = errors.New("macOS's keychain prompt was denied or cancelled")
	ErrKeychainNoAnswer = errors.New("macOS's keychain prompt got no answer in time")
	ErrKeychainWaiting  = errors.New("magpie is waiting for an answer to macOS's keychain prompt")
	ErrKeychainUnread   = errors.New("the keychain didn't give it to magpie")
)

// SecurityKeychain invokes macOS's `security` binary.
type SecurityKeychain struct{}

func (SecurityKeychain) Find(service, account string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), KeychainAsk)
	defer cancel()
	out, err := proc.CommandContext(ctx, "security", "find-generic-password", "-s", service, "-a", account, "-w").Output()
	if err != nil {
		return nil, keychainError(ctx, err)
	}
	b, _ := KeychainText(bytes.TrimSpace(out))
	return b, nil
}

func (SecurityKeychain) Stat(service, account string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), KeychainWait)
	defer cancel()
	out, err := proc.CommandContext(ctx, "security", "find-generic-password", "-s", service, "-a", account).Output()
	if err != nil {
		return "", keychainError(ctx, err)
	}
	return keychainMdat(out)
}

// keychainMdat is the "mdat" attribute of `security`'s listing of an item.
func keychainMdat(out []byte) (string, error) {
	for line := range bytes.Lines(out) {
		if _, v, ok := bytes.Cut(line, []byte(`"mdat"<timedate>=`)); ok {
			if v = bytes.TrimSpace(v); len(v) > 0 {
				return string(v), nil
			}
		}
	}
	return "", errors.New("the keychain item has no modification date")
}

func (SecurityKeychain) Put(service, account string, secret []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), KeychainWait)
	defer cancel()
	if err := proc.CommandContext(ctx, "security", "add-generic-password", "-U", "-s", service, "-a", account, "-w", string(secret)).Run(); err != nil {
		return errors.New("the keychain didn't take the sign-in")
	}
	return nil
}

func (SecurityKeychain) Remove(service, account string) error {
	ctx, cancel := context.WithTimeout(context.Background(), KeychainWait)
	defer cancel()
	if err := proc.CommandContext(ctx, "security", "delete-generic-password", "-s", service, "-a", account).Run(); err != nil && !keychainItemMissing(err) {
		return errors.New("the keychain didn't remove the sign-in")
	}
	return nil
}

// keychainError says what a failed `security` read was: no item, the
// prompt refused, no answer in time, or something else.
func keychainError(ctx context.Context, err error) error {
	var exit *exec.ExitError
	switch {
	case keychainItemMissing(err):
		return fs.ErrNotExist
	case ctx.Err() != nil:
		return ErrKeychainNoAnswer
	case errors.As(err, &exit) && (exit.ExitCode() == 51 || exit.ExitCode() == 128):
		return ErrKeychainRefused
	}
	return ErrKeychainUnread
}

// keychainItemMissing: `security` exits 44 for errSecItemNotFound
// (-25300; it exits with the status' low byte).
func keychainItemMissing(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 44
}

// KeychainAccount is Codex's compute_store_key: the home made
// canonical where it can be (else as given), SHA-256, its first 16 hex
// digits after "cli|".
func KeychainAccount(home string) string {
	p := home
	if abs, err := filepath.Abs(home); err == nil {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			p = real
		}
	}
	sum := sha256.Sum256([]byte(p))
	return "cli|" + hex.EncodeToString(sum[:])[:16]
}

// StoreSetting is what config.toml in a Codex home says of where
// the sign-in is kept.
type StoreSetting struct {
	Mode    string // file, keyring, auto or ephemeral
	Secrets bool   // [features] secret_auth_storage
}

// ReadStoreSetting reads config.toml as Codex does: no file or no
// key is "file". A file that doesn't parse, or a value Codex doesn't
// know (it would refuse to start), is an error: where the sign-in is
// isn't known.
func ReadStoreSetting(home string) (StoreSetting, error) {
	path := filepath.Join(home, "config.toml")
	s, err := filememo.Read("codex credential store", path, func(b []byte) (StoreSetting, error) {
		var c struct {
			Store    string         `toml:"cli_auth_credentials_store"`
			Features map[string]any `toml:"features"`
		}
		if err := toml.Unmarshal(edit.TOMLWithout(b, "projects"), &c); err != nil {
			return StoreSetting{}, fmt.Errorf("%s doesn't read as TOML", path)
		}
		s := StoreSetting{Mode: c.Store, Secrets: SecretAuthStorageDefault}
		if v, ok := c.Features["secret_auth_storage"].(bool); ok {
			s.Secrets = v
		}
		return s, nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return StoreSetting{Mode: "file", Secrets: SecretAuthStorageDefault}, nil
	}
	if err != nil {
		return StoreSetting{}, err
	}
	switch s.Mode {
	case "":
		s.Mode = "file"
	case "file", "keyring", "auto", "ephemeral":
	default:
		return StoreSetting{}, fmt.Errorf("cli_auth_credentials_store = %q in %s isn't one Codex knows", s.Mode, path)
	}
	return s, nil
}

// KeychainItem reports whether the store is the keychain item magpie reads.
func (s StoreSetting) KeychainItem() bool {
	return (s.Mode == "keyring" || s.Mode == "auto") && !s.Secrets && KeychainHere
}

// where names the store keyring and auto mean here.
func (s StoreSetting) where() string {
	switch {
	case s.Secrets:
		return "Codex's encrypted auth storage (features.secret_auth_storage)"
	case runtime.GOOS == "darwin" || KeychainHere:
		return "the macOS keychain"
	}
	return "the system keychain"
}

// StoreError: Codex keeps its sign-in where magpie couldn't read it,
// so whether it is signed in, and to whom, isn't known.
type StoreError struct {
	Setting StoreSetting
	Config  string
	Cause   error // nil: a store magpie doesn't read on this system
}

func (e *StoreError) Error() string {
	if e.Setting.Mode == "ephemeral" {
		return fmt.Sprintf("Codex keeps its sign-in in its own memory (cli_auth_credentials_store = \"ephemeral\" in %s), which no other program can read", e.Config)
	}
	if e.Cause != nil {
		return fmt.Sprintf("Codex keeps its sign-in in %s (cli_auth_credentials_store = %q in %s), and %v", e.Setting.where(), e.Setting.Mode, e.Config, e.Cause)
	}
	return fmt.Sprintf("Codex keeps its sign-in in %s (cli_auth_credentials_store = %q in %s), which magpie doesn't read", e.Setting.where(), e.Setting.Mode, e.Config)
}

// Store is where a Codex sign-in was read from, so that a refresh
// writes its rotated tokens back there.
type Store struct {
	home     string
	keychain bool
}

func (s Store) file() string { return filepath.Join(s.home, "auth.json") }

// File returns the auth.json path for this Codex home.
func (s Store) File() string { return s.file() }

// Keychain reports whether this store reads/writes the system keychain rather
// than auth.json.
func (s Store) Keychain() bool { return s.keychain }

// codexKeychainCache keeps what the keychain gave for a home: reading the
// secret may put a prompt in front of the user, and every request and
// page reads the sign-in. A read is kept while the item is unchanged:
// after codexKeychainCheck its modification date is looked at again
// (Stat, no prompt), and the secret is read again only when that moved,
// so an Allow given once isn't asked for again at the next poll (#2367).
// A refusal, or a prompt with no answer, is kept 10 minutes, so that a
// prompt isn't put up again at once (as Copilot's, copilotSecret), or
// until Try again (RetryCodexKeychain).
//
// codexKeychainMu guards the maps only; no `security` runs under it. One
// read of the secret at a time per item (codexKeychainAsks): two at once
// would put up two prompts. A reader waits keychainHold for it at most;
// the read goes on while the user answers, and what it gets is kept.
var (
	codexKeychainMu    sync.Mutex
	codexKeychainCache = map[string]codexKeychainRead{}
	codexKeychainAsks  = map[string]*codexKeychainAsk{}
	// codexKeychainGen: a read begun before resetCodexKeychain isn't kept
	codexKeychainGen uint64
)

type codexKeychainRead struct {
	b       []byte
	err     error
	mdat    string    // the item's modification date when b was read; "" not known
	at      time.Time // when it was read
	checked time.Time // when the item was last seen unchanged
}

// codexKeychainAsk is a read of the secret in flight; b and err are set
// before done closes.
type codexKeychainAsk struct {
	done  chan struct{}
	start time.Time
	b     []byte
	err   error
}

const (
	codexKeychainCheck   = 10 * time.Second
	codexKeychainRefused = 10 * time.Minute
)

// keychainHold is how long a reader waits on a read of the secret in
// flight, counted from when the read began: one with no prompt is done
// well within it, and a reader that comes while a prompt is up is told so
// at once (errKeychainWaiting) instead of waiting on the user.
var KeychainHold = 5 * time.Second

// FindKeychain reads the item for home; fresh looks at the item now,
// for a read whose tokens will be spent or saved, and asks again after a
// refusal.
func FindKeychain(home string, fresh bool) ([]byte, error) {
	account := KeychainAccount(home)
	now := time.Now()
	codexKeychainMu.Lock()
	r, kept := codexKeychainCache[account]
	switch {
	case !kept:
	case r.err == nil:
		if !fresh && now.Sub(r.checked) < codexKeychainCheck {
			codexKeychainMu.Unlock()
			return r.b, nil
		}
		if !fresh {
			// others go by it while this reader looks
			r.checked = now
			codexKeychainCache[account] = r
		}
	case errors.Is(r.err, fs.ErrNotExist):
		if !fresh && now.Sub(r.at) < codexKeychainCheck {
			codexKeychainMu.Unlock()
			return nil, r.err
		}
		kept = false
	default:
		if !fresh && now.Sub(r.at) < codexKeychainRefused {
			codexKeychainMu.Unlock()
			return nil, r.err
		}
		kept = false
	}
	gen := codexKeychainGen
	codexKeychainMu.Unlock()
	if kept {
		mdat, err := ActiveKeychain.Stat(KeychainService, account)
		switch {
		case err == nil && r.mdat != "" && mdat == r.mdat:
			keepCodexKeychainRead(account, gen, r.at, codexKeychainRead{b: r.b, mdat: r.mdat, at: r.at, checked: time.Now()})
			return r.b, nil
		case errors.Is(err, fs.ErrNotExist):
			keepCodexKeychainRead(account, gen, r.at, codexKeychainRead{err: err, at: time.Now()})
			return nil, err
		case err != nil && !fresh:
			// not known whether it changed: the last read stands
			return r.b, nil
		}
		// changed, or not known for a read that will be spent
	}
	return askCodexKeychain(account)
}

// keepCodexKeychainRead keeps r for account unless the keychain was reset,
// or a newer read kept, since the one it replaces (read at was).
func keepCodexKeychainRead(account string, gen uint64, was time.Time, r codexKeychainRead) {
	codexKeychainMu.Lock()
	defer codexKeychainMu.Unlock()
	if cur, ok := codexKeychainCache[account]; gen != codexKeychainGen || ok && cur.at.After(was) {
		return
	}
	codexKeychainCache[account] = r
}

// askCodexKeychain reads the secret, or joins the read in flight.
func askCodexKeychain(account string) ([]byte, error) {
	codexKeychainMu.Lock()
	a := codexKeychainAsks[account]
	if a == nil {
		a = &codexKeychainAsk{done: make(chan struct{}), start: time.Now()}
		codexKeychainAsks[account] = a
		go a.run(account, ActiveKeychain, codexKeychainGen)
	}
	codexKeychainMu.Unlock()
	hold := time.NewTimer(max(0, KeychainHold-time.Since(a.start)))
	defer hold.Stop()
	select {
	case <-a.done:
		return a.b, a.err
	case <-hold.C:
	}
	select {
	case <-a.done:
		return a.b, a.err
	default:
		return nil, ErrKeychainWaiting
	}
}

func (a *codexKeychainAsk) run(account string, k Keychain, gen uint64) {
	// the date before the secret: an item changed while the prompt was up
	// reads as changed at the next look
	mdat, err := k.Stat(KeychainService, account)
	var b []byte
	if !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			mdat = ""
		}
		b, err = k.Find(KeychainService, account)
		if err == nil {
			var obj map[string]json.RawMessage
			if json.Unmarshal(b, &obj) != nil || obj == nil {
				b, err = nil, errors.New("the keychain item isn't a Codex sign-in magpie can read")
			}
		}
	}
	now := time.Now()
	codexKeychainMu.Lock()
	if cur, ok := codexKeychainCache[account]; gen == codexKeychainGen && (!ok || !cur.at.After(a.start)) {
		codexKeychainCache[account] = codexKeychainRead{b: b, err: err, mdat: mdat, at: now, checked: now}
	}
	if codexKeychainAsks[account] == a {
		delete(codexKeychainAsks, account)
	}
	a.b, a.err = b, err
	codexKeychainMu.Unlock()
	close(a.done)
}

// keepCodexKeychain keeps what magpie itself just wrote to the item for
// home, at the item's date now.
func keepCodexKeychain(home string, b []byte) {
	account := KeychainAccount(home)
	mdat, err := ActiveKeychain.Stat(KeychainService, account)
	if err != nil {
		mdat = ""
	}
	now := time.Now()
	codexKeychainMu.Lock()
	codexKeychainCache[account] = codexKeychainRead{b: b, mdat: mdat, at: now, checked: now}
	codexKeychainMu.Unlock()
}

// ForgetKeychain forces the next read to re-stat cached keychain items while
// preserving refusal backoff.
func ForgetKeychain() {
	codexKeychainMu.Lock()
	defer codexKeychainMu.Unlock()
	for account, r := range codexKeychainCache {
		switch {
		case r.err == nil:
			r.checked = time.Time{}
			codexKeychainCache[account] = r
		case errors.Is(r.err, fs.ErrNotExist):
			delete(codexKeychainCache, account)
		}
	}
}

// ResetKeychain drops all cached keychain state and bumps the generation.
func ResetKeychain() {
	codexKeychainMu.Lock()
	clear(codexKeychainCache)
	clear(codexKeychainAsks)
	codexKeychainGen++
	codexKeychainMu.Unlock()
}

// RetryKeychain performs a fresh keychain read for home and calls forgetAccounts on return.
func RetryKeychain(home string, forgetAccounts func()) error {
	if forgetAccounts != nil {
		defer forgetAccounts()
	}
	_, _, err := ReadLogin(home, true)
	var se *StoreError
	if errors.As(err, &se) && se.Cause != nil {
		return se.Cause
	}
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("there is no Codex sign-in in the keychain")
	}
	return err
}

// KeychainUnread reports whether err indicates a retryable keychain read failure.
func KeychainUnread(err error) bool {
	var se *StoreError
	return errors.As(err, &se) && se.Setting.KeychainItem() &&
		(errors.Is(se.Cause, ErrKeychainRefused) || errors.Is(se.Cause, ErrKeychainNoAnswer) ||
			errors.Is(se.Cause, ErrKeychainWaiting) || errors.Is(se.Cause, ErrKeychainUnread))
}

// ReadLogin reads Codex's sign-in under home and reports the backing store.
func ReadLogin(home string, fresh bool) ([]byte, Store, error) {
	st := Store{home: home}
	if discoveryOff() {
		return nil, st, ErrAccountDiscoveryOff
	}
	s, err := ReadStoreSetting(home)
	if err != nil {
		b, err := readAccountFile(st.file())
		return b, st, err
	}
	cfg := filepath.Join(home, "config.toml")
	switch {
	case s.Mode == "ephemeral":
		return nil, st, &StoreError{Setting: s, Config: cfg}
	case s.KeychainItem():
		b, kerr := FindKeychain(home, fresh)
		if kerr == nil {
			st.keychain = true
			return b, st, nil
		}
		if s.Mode == "keyring" {
			if errors.Is(kerr, fs.ErrNotExist) {
				return nil, st, kerr
			}
			return nil, st, &StoreError{Setting: s, Config: cfg, Cause: kerr}
		}
		b, err := readAccountFile(st.file())
		if err != nil && !errors.Is(kerr, fs.ErrNotExist) {
			return nil, st, &StoreError{Setting: s, Config: cfg, Cause: kerr}
		}
		return b, st, err
	case s.Mode == "keyring":
		return nil, st, &StoreError{Setting: s, Config: cfg}
	case s.Mode == "auto":
		b, err := readAccountFile(st.file())
		if errors.Is(err, fs.ErrNotExist) {
			return nil, st, &StoreError{Setting: s, Config: cfg}
		}
		return b, st, err
	}
	b, err := readAccountFile(st.file())
	return b, st, err
}

// Write puts a sign-in back into the store it was read from.
func (s Store) Write(b []byte) error {
	if discoveryOff() {
		return ErrAccountDiscoveryOff
	}
	if !s.keychain {
		return WritePrivate(s.file(), append(bytes.TrimSpace(b), '\n'))
	}
	var one bytes.Buffer
	if err := json.Compact(&one, b); err != nil {
		return errors.New("the Codex sign-in to save isn't JSON")
	}
	if err := ActiveKeychain.Put(KeychainService, KeychainAccount(s.home), one.Bytes()); err != nil {
		ForgetKeychain()
		return err
	}
	keepCodexKeychain(s.home, one.Bytes())
	return nil
}

// SaveLogin writes b as Codex's active sign-in under home.
func SaveLogin(home string, b []byte) error {
	if discoveryOff() {
		return ErrAccountDiscoveryOff
	}
	s, err := ReadStoreSetting(home)
	if err != nil {
		return fmt.Errorf("where Codex keeps its sign-in isn't known (%v); nothing was changed", err)
	}
	st := Store{home: home}
	cfg := filepath.Join(home, "config.toml")
	switch {
	case s.Mode == "ephemeral":
		return &StoreError{Setting: s, Config: cfg}
	case s.KeychainItem():
		_, kerr := FindKeychain(home, true)
		if kerr != nil && !errors.Is(kerr, fs.ErrNotExist) {
			return &StoreError{Setting: s, Config: cfg, Cause: kerr}
		}
		st.keychain = true
		werr := st.Write(b)
		if werr == nil || s.Mode == "keyring" || kerr == nil {
			return werr
		}
		st.keychain = false
	case s.Mode == "keyring":
		return &StoreError{Setting: s, Config: cfg}
	case s.Mode == "auto":
		if _, err := os.Stat(st.file()); err != nil {
			return &StoreError{Setting: s, Config: cfg}
		}
	}
	return st.Write(b)
}

// DeleteLogin removes Codex's sign-in from both keychain and auth.json under home.
func DeleteLogin(home string) error {
	if discoveryOff() {
		return ErrAccountDiscoveryOff
	}
	s, err := ReadStoreSetting(home)
	if err != nil {
		return fmt.Errorf("where Codex keeps its sign-in isn't known (%v); nothing was changed", err)
	}
	cfg := filepath.Join(home, "config.toml")
	switch {
	case s.Mode == "ephemeral":
		return &StoreError{Setting: s, Config: cfg}
	case s.KeychainItem():
		err := ActiveKeychain.Remove(KeychainService, KeychainAccount(home))
		ForgetKeychain()
		if err != nil {
			return err
		}
	case s.Mode == "keyring":
		return &StoreError{Setting: s, Config: cfg}
	}
	defer filememo.Forget()
	if err := os.Remove(filepath.Join(home, "auth.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// SignIn reads Codex's sign-in under dir.
func SignIn(dir string) (b []byte, ok bool) {
	b, _, err := ReadLogin(dir, false)
	return b, err == nil
}

// SignInKnown reads Codex's sign-in under dir and reports whether absence is known.
func SignInKnown(dir string) (b []byte, ok, known bool) {
	b, _, err := ReadLogin(dir, false)
	if err != nil {
		var se *StoreError
		gone := errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrAccountDiscoveryOff) ||
			errors.As(err, &se) && se.Cause == nil
		return nil, false, gone
	}
	if !json.Valid(b) {
		return nil, false, false
	}
	return b, true, true
}

// KeychainForTest installs a find-only test keychain and returns a restore func.
func KeychainForTest(find func(service, account string) ([]byte, error)) (restore func()) {
	old, oldHere := ActiveKeychain, KeychainHere
	ActiveKeychain, KeychainHere = findOnly(find), true
	ResetKeychain()
	return func() {
		ActiveKeychain, KeychainHere = old, oldHere
		ResetKeychain()
	}
}

type findOnly func(service, account string) ([]byte, error)

func (f findOnly) Find(service, account string) ([]byte, error) { return f(service, account) }

func (f findOnly) Stat(service, account string) (string, error) {
	b, err := f(service, account)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8]), nil
}
func (findOnly) Put(string, string, []byte) error {
	return errors.New("this test's keychain takes nothing")
}
func (findOnly) Remove(string, string) error {
	return errors.New("this test's keychain removes nothing")
}

// AgeKeychainForTest shifts cached timestamps for account backwards by ago.
func AgeKeychainForTest(account string, ago time.Duration) {
	codexKeychainMu.Lock()
	defer codexKeychainMu.Unlock()
	r := codexKeychainCache[account]
	r.at, r.checked = r.at.Add(-ago), r.checked.Add(-ago)
	codexKeychainCache[account] = r
}

// KeychainAskDoneForTest returns the completion channel for an in-flight
// keychain prompt for account, or nil if none is active.
func KeychainAskDoneForTest(account string) <-chan struct{} {
	codexKeychainMu.Lock()
	defer codexKeychainMu.Unlock()
	if a := codexKeychainAsks[account]; a != nil {
		return a.done
	}
	return nil
}

// KeychainText decodes hex-encoded JSON printed by `security find-generic-password -w`.
func KeychainText(out []byte) ([]byte, bool) {
	if len(out) == 0 || len(out)%2 != 0 || out[0] == '{' {
		return out, false
	}
	b, err := hex.DecodeString(string(out))
	if err != nil || !json.Valid(b) {
		return out, false
	}
	return b, true
}
