package codex

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/steady"
)

// ErrAccountDiscoveryOff is returned when subscription account discovery is
// disabled in settings or via MAGPIE_NO_ACCOUNTS=1.
var ErrAccountDiscoveryOff = errors.New("subscription accounts are off in magpie (Settings › Privacy, or `magpie accounts discovery on`)")

func discoveryOff() bool { return settings.AccountDiscoveryOff() }

func readAccountFile(path string) ([]byte, error) {
	if discoveryOff() {
		return nil, ErrAccountDiscoveryOff
	}
	return os.ReadFile(path)
}

type authTokens struct {
	Tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	} `json:"tokens"`
}

// WritePrivate replaces path with b (0600) atomically, skipping unchanged files
// and invalidating filememo when modified.
func WritePrivate(path string, b []byte) error {
	if fileHolds(path, b, 0o600) {
		return nil
	}
	defer filememo.Forget()
	path, err := edit.Target(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return steady.WriteFile(path, b, 0o600)
}

// WriteChanged writes b to path with perm atomically only if content or mode differs.
func WriteChanged(path string, b []byte, perm os.FileMode) error {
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

func accountKey(user string) string {
	return strings.ToLower(strings.TrimSpace(user))
}
