package protocol

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// sigStore keeps Gemini's thought signatures that a tool call's id refers
// to (#2411), one file per signature under magpie's folder, named by its
// hash: the same signature is one file however often it comes, and two
// magpies writing it write the same bytes. A file is written whole
// (temp-and-rename) so a reader never sees half of one. A signature not
// read for SigKeep is removed; its call then goes to Gemini as unsigned
// history, which Gemini takes.
const (
	sigKeyBytes = 12 // 16 base64url characters in the id
	SigKeep     = 90 * 24 * time.Hour
)

var (
	sigDirSlot hook.Slot[func() string]

	sigPruneMu        sync.Mutex
	sigPrunedAt       time.Time
	sigPruneTickNanos atomic.Int64
)

func init() {
	sigPruneTickNanos.Store(int64(time.Hour))
}

// SigDir returns the directory storing Gemini thought signatures.
func SigDir() string {
	if fn, ok := sigDirSlot.Get(); ok && fn != nil {
		return fn()
	}
	return filepath.Join(settings.Dir(), "gemini-signatures")
}

// SetSigDir overrides the signature storage directory (for tests) and returns
// a restore closure.
func SetSigDir(fn func() string) func() {
	return sigDirSlot.Set(fn)
}

// SetSigPruneTick overrides the signature prune interval (for tests) and
// returns a restore closure.
func SetSigPruneTick(d time.Duration) func() {
	prev := sigPruneTickNanos.Swap(int64(d))
	return func() { sigPruneTickNanos.Store(prev) }
}

func SigKey(sig string) string {
	h := sha256.Sum256([]byte(sig))
	return base64.RawURLEncoding.EncodeToString(h[:sigKeyBytes])
}

// KeepSignature stores sig and gives the key an id refers to it by, or ""
// when it couldn't be stored: the id then carries the signature itself.
func KeepSignature(sig string) string {
	key, dir := SigKey(sig), SigDir()
	path := filepath.Join(dir, key)
	if b, err := os.ReadFile(path); err == nil && string(b) == sig {
		now := time.Now()
		os.Chtimes(path, now, now)
		return key
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return ""
	}
	_, werr := tmp.WriteString(sig)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		os.Remove(tmp.Name())
		return ""
	}
	pruneSignatures(dir)
	return key
}

// KeptSignature is the signature stored under key, or "" when magpie no
// longer has it or its file doesn't hash to key.
func KeptSignature(key string) string {
	if len(key) != base64.RawURLEncoding.EncodedLen(sigKeyBytes) {
		return ""
	}
	if _, err := base64.RawURLEncoding.DecodeString(key); err != nil {
		return ""
	}
	path := filepath.Join(SigDir(), key)
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 || SigKey(string(b)) != key {
		return ""
	}
	now := time.Now()
	os.Chtimes(path, now, now)
	return string(b)
}

// pruneSignatures removes, at most once per sigPruneTickNanos, the signatures
// not read for SigKeep and temp files a write left behind.
func pruneSignatures(dir string) {
	sigPruneMu.Lock()
	if time.Since(sigPrunedAt) < time.Duration(sigPruneTickNanos.Load()) {
		sigPruneMu.Unlock()
		return
	}
	sigPrunedAt = time.Now()
	sigPruneMu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		age := time.Since(info.ModTime())
		if age > SigKeep || (e.Name()[0] == '.' && age > time.Hour) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Which provider gave a signature (a reply's tool call or text): a
// signature goes back only to the provider that gave it (ownSignatures).
// Vertex AI and AI Studio serve the same Gemini models, and a routing
// group of both falls over from one to the other mid-conversation; the
// other answers a signature it didn't give with 400 "Corrupted thought
// signature" (mimi001234 on Discord). It is kept beside the signature,
// <key>.by, the provider's id in it, keyed by the signature's hash, so
// it reads the same whichever way the signature came back: in a call's
// id, in extra_content, or in a Gemini client's own thoughtSignature.
const signerExt = ".by"

// NoteSigner records that provider by gave sig. A record that couldn't
// be written leaves the signature's giver unknown (SignerOf).
func NoteSigner(sig, by string) {
	if sig == "" || by == "" || sig == SkipSignature {
		return
	}
	dir := SigDir()
	path := filepath.Join(dir, SigKey(sig)+signerExt)
	if b, err := os.ReadFile(path); err == nil && string(b) == by {
		now := time.Now()
		os.Chtimes(path, now, now)
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(by)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		os.Remove(tmp.Name())
		return
	}
	pruneSignatures(dir)
}

// SignerOf is the id of the provider that gave sig, or "" when magpie
// doesn't know: a signature from before signers were kept, one whose
// record couldn't be written or read, or one a client made up.
func SignerOf(sig string) string {
	if sig == "" || sig == SkipSignature {
		return ""
	}
	path := filepath.Join(SigDir(), SigKey(sig)+signerExt)
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	now := time.Now()
	os.Chtimes(path, now, now)
	return string(b)
}

// ForeignSignature says sig is known to come from a provider other than
// by. A signature whose giver isn't known goes as it did before signers
// were kept: dropping it would cost every conversation from before the
// upgrade its signatures on the very provider that gave them, and the
// one that can't read it says so (signatureRefused), which is answered
// by asking again without.
func ForeignSignature(sig, by string) bool {
	from := SignerOf(sig)
	return from != "" && from != by
}
