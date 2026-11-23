// Package archive provides request-archive naming, disk/bucket storage and
// retention pruning, temporary-file body spooling, and masked wire-header
// diagnostics.
package archive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/hook"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Header carries a call's archive id on its HTTP response.
const Header = "X-Magpie-Archive-Id"

// Putter is a bucket or local store the archive writes JSON records to.
type Putter interface {
	Put(ctx context.Context, name string, data []byte) error
}

// Keeper is a bucket that can be listed and pruned (e.g. davsync.Bucket).
type Keeper interface {
	Each(ctx context.Context, prefix string, f func(name string, size int64)) error
	Delete(ctx context.Context, name string) error
	Where() string
}

// Part is one side of an archived call: the request, or the response.
type Part struct {
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Status  int                 `json:"status,omitempty"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
	// Size is the whole body's size, in bytes, as the gateway had it, before
	// its secrets were taken out; none in an archive from before #447.
	Size int64 `json:"size,omitempty"`
	// Truncated: only the start of the body is kept — its first
	// RequestArchiveMaxMB, or, in an archive from before #447 (no Size),
	// its first 256 KB.
	Truncated bool `json:"truncated,omitempty"`
}

var bucketSlot hook.Slot[func() (Putter, bool)]

// SetBucket installs the S3 archive bucket provider (wired by main) and
// returns a function restoring the previous provider.
func SetBucket(fn func() (Putter, bool)) (restore func()) {
	return bucketSlot.Set(fn)
}

// Bucket invokes the registered S3 archive bucket provider, if any.
func Bucket() (Putter, bool) {
	fn, ok := bucketSlot.Get()
	if !ok {
		return nil, false
	}
	return fn()
}

// Limit is how much of each body the archive keeps, in bytes:
// settings' RequestArchiveMaxMB, 32 MiB unless set, at most 1 GiB.
func Limit() int64 {
	mb := settings.Shared().RequestArchiveMaxMB
	if mb <= 0 {
		mb = 32
	}
	return int64(min(mb, 1024)) << 20
}

// Dest is where a call is archived, and false when it isn't: the S3
// bucket sync is to while RequestArchive is on, or, with no bucket, this
// computer's folder while RequestArchiveLocal is on (local.go). A bucket
// that goes away never sends calls to the disk in its place: that takes
// the local switch, turned on at this computer.
func Dest() (Putter, bool) {
	s := settings.Load()
	if !s.RequestArchive && !s.RequestArchiveLocal {
		return nil, false // off, as it is unless turned on: sync's file isn't read
	}
	if b, ok := Bucket(); ok && b != nil {
		return b, s.RequestArchive
	}
	if s.RequestArchiveLocal {
		return Local(), true
	}
	return nil, false
}

// NewID generates a new call's archive name ("<date>/<id>") and id.
func NewID(start time.Time) (name, id string) {
	b := make([]byte, 8)
	rand.Read(b)
	id = start.UTC().Format("150405") + "-" + hex.EncodeToString(b)
	return start.UTC().Format("2006-01-02") + "/" + id, id
}

// Name is where the archive keeps the call named "<date>/<id>", under the
// bucket's magpie folder; false for a name not of that shape, which is
// never one magpie made.
func Name(date, id string) (string, bool) {
	if _, err := time.Parse("2006-01-02", date); err != nil || len(id) == 0 || len(id) > 64 {
		return "", false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '-') {
			return "", false
		}
	}
	return "archive/" + date + "/" + id + ".json", true
}

// IsObject reports whether name, as a bucket lists it, is a call magpie
// archived: "archive/<date>/<id>.json" of Name's shape.
func IsObject(name string) bool {
	rest, ok := strings.CutPrefix(name, "archive/")
	date, base, ok2 := strings.Cut(rest, "/")
	id, ok3 := strings.CutSuffix(base, ".json")
	if !ok || !ok2 || !ok3 {
		return false
	}
	n, ok := Name(date, id)
	return ok && n == name
}
