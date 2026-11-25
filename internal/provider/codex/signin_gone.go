package codex

// A ChatGPT sign-in OpenAI has refused to refresh for good (jjt on
// Discord, #4308: revoked, or failed for good). Codex keeps such a
// sign-in's auth.json as it was and remembers the refusal in memory alone
// (codex-rs login/src/auth/manager.rs permanent_refresh_failure), so
// magpie read the file as a sign-in and wired Codex beside it, on its
// built-in provider. Every turn there, magpie's models too, then failed at
// Codex's workspace routing discovery (401), and Codex's picker had none of
// magpie's models. magpie refreshes the sign-in itself (codexTokenRenewing,
// on a usage read), so it hears OpenAI's refusal too: kept here for the
// refresh token refused, which the agent package reads as no sign-in
// (CodexSignInGone). A sign-in made again has another refresh token, which
// nothing here names: it counts again with no step of the user's.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/lastgood"
)

// codexGoneMu guards the record's file.
var codexGoneMu sync.Mutex

// GonePath is the record: a Codex home's folder to the hash of the
// refresh token OpenAI refused for good there.
func GonePath(stateDir string) string { return filepath.Join(stateDir, "codex-signin-gone.json") }

// GoneHash names a refresh token in the record without keeping it.
func GoneHash(refresh string) string {
	h := sha256.Sum256([]byte(refresh))
	return hex.EncodeToString(h[:])
}

// ReadGone reads the record. None yet is empty; a file that can't be
// read or doesn't parse is an error: what it says is unknown.
func ReadGone(stateDir string) (map[string]string, error) {
	m := map[string]string{}
	b, err := os.ReadFile(GonePath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// RefreshCode is the code a token endpoint's refusal carries.
func RefreshCode(b []byte) string {
	var v map[string]json.RawMessage
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	text := func(r json.RawMessage) string {
		var s string
		if json.Unmarshal(r, &s) == nil && strings.TrimSpace(s) != "" {
			return s
		}
		return ""
	}
	if s := text(v["error"]); s != "" {
		return s
	}
	var e map[string]json.RawMessage
	if json.Unmarshal(v["error"], &e) == nil {
		if s := text(e["code"]); s != "" {
			return s
		}
	}
	return text(v["code"])
}

// RefreshGone says a refresh refusal is permanent.
func RefreshGone(status int, body []byte) bool {
	code := strings.ToLower(RefreshCode(body))
	switch {
	case code == "refresh_token_expired", code == "refresh_token_reused", code == "refresh_token_invalidated":
		return true
	case status == http.StatusBadRequest && code == "invalid_grant":
		return true
	}
	return status == http.StatusUnauthorized && code != ""
}

// RefreshGoneError wraps a permanent token refresh refusal.
type RefreshGoneError struct{ Err error }

func (e RefreshGoneError) Error() string { return e.Err.Error() }
func (e RefreshGoneError) Unwrap() error { return e.Err }

// NoteSignInGone keeps refresh, the refresh token OpenAI just refused
// for good, as dead for the Codex home dir while the store still holds it.
func NoteSignInGone(stateDir, codexHomeDir, dir, refresh string) {
	if refresh == "" {
		return
	}
	b, _, err := ReadLogin(dir, true)
	var a authTokens
	if err != nil || json.Unmarshal(b, &a) != nil || a.Tokens.RefreshToken != refresh {
		return
	}
	SetGone(stateDir, codexHomeDir, dir, GoneHash(refresh))
}

// ForgetSignInGone removes dir from the permanent-refusal record.
func ForgetSignInGone(stateDir, codexHomeDir, dir string) {
	SetGone(stateDir, codexHomeDir, dir, "")
}

// SetGone records hash for dir ("" forgets it), notifying catalog on change.
func SetGone(stateDir, codexHomeDir, dir, hash string) {
	codexGoneMu.Lock()
	defer codexGoneMu.Unlock()
	k := filepath.Clean(dir)
	m, err := ReadGone(stateDir)
	if err != nil {
		if hash == "" {
			return
		}
		m = map[string]string{}
	}
	if m[k] == hash {
		return
	}
	if hash == "" {
		delete(m, k)
	} else {
		m[k] = hash
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		err = lastgood.KeepUnparsed(GonePath(stateDir), lastgood.Into[map[string]string])
	}
	if err == nil {
		err = WritePrivate(GonePath(stateDir), append(out, '\n'))
	}
	if err != nil {
		log.Printf("codex: keeping that the sign-in in %s is gone: %v", dir, err)
		return
	}
	if hash != "" {
		log.Printf("codex: OpenAI refused the sign-in in %s for good; magpie takes Codex as signed out until it is signed in again", dir)
	}
	if k == filepath.Clean(codexHomeDir) {
		WasGone.Store(hash != "")
	}
	catalog.Touched()
}

// SignInGone reports whether auth from dir was permanently refused on refresh.
func SignInGone(stateDir, dir string, auth []byte) (gone, known bool) {
	m, err := ReadGone(stateDir)
	if err != nil {
		var a authTokens
		if json.Unmarshal(auth, &a) != nil || a.Tokens.RefreshToken == "" {
			return false, true
		}
		return false, false
	}
	want := m[filepath.Clean(dir)]
	if want == "" {
		return false, true
	}
	var a authTokens
	if json.Unmarshal(auth, &a) != nil || a.Tokens.RefreshToken == "" {
		return false, true
	}
	return want == GoneHash(a.Tokens.RefreshToken), true
}

// WasGone tracks whether Codex's own sign-in was gone at the last look.
var WasGone atomic.Bool

// NoteGoneNow updates catalog when Codex's own sign-in transitions into or out
// of the permanently refused state.
func NoteGoneNow(stateDir, codexHomeDir string) {
	b, ok, known := SignInKnown(codexHomeDir)
	if !known {
		return
	}
	gone := false
	if ok {
		if gone, known = SignInGone(stateDir, codexHomeDir, b); !known {
			return
		}
	}
	if WasGone.Swap(gone) != gone {
		catalog.Touched()
	}
}

// NoteSignInGoneForTest records refresh as permanently refused in dir and
// returns the record path.
func NoteSignInGoneForTest(stateDir, codexHomeDir, dir, refresh string) (record string) {
	SetGone(stateDir, codexHomeDir, dir, GoneHash(refresh))
	return GonePath(stateDir)
}
