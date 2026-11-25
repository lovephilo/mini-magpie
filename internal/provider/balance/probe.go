package balance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ProbePaths are the relay balance paths probed in order when a manually added
// relay has no configured BalanceURL.
var ProbePaths = []string{Sub2APIKeyUsage, NewAPIKeyUsage}

// NoProbeHosts are hosted gateways that do not expose a relay balance or
// group-rate API.
var NoProbeHosts = []string{"opencode.ai", "api.cline.bot"}

// Probe cache TTLs.
const (
	ProbeHitTTL  = 24 * time.Hour
	ProbeMissTTL = 6 * time.Hour
	ProbeDownTTL = 5 * time.Minute
)

// ProbeFound holds one cached probe result.
type ProbeFound struct {
	URL   string
	Until time.Time
}

type probeSaved struct {
	URL   string    `json:"url,omitempty"`
	Until time.Time `json:"until"`
}

// ProbeLocal controls whether loopback relay hosts may be probed (test seam).
var probeLocalMu sync.RWMutex
var probeLocal bool

// SetProbeLocal enables or disables loopback probing (tests only).
func SetProbeLocal(v bool) {
	probeLocalMu.Lock()
	probeLocal = v
	probeLocalMu.Unlock()
}

// IsProbeLocal reports whether loopback probing is enabled.
func IsProbeLocal() bool {
	probeLocalMu.RLock()
	v := probeLocal
	probeLocalMu.RUnlock()
	return v
}

var probed struct {
	sync.Mutex
	m    map[string]ProbeFound
	path string
}

// ProbesPath returns the balance-probes.json path inside dir.
func ProbesPath(dir string) string {
	return filepath.Join(dir, "balance-probes.json")
}

// ResetProbed clears the in-memory probe cache (tests).
func ResetProbed() {
	probed.Lock()
	probed.m = nil
	probed.path = ""
	probed.Unlock()
}

// MutateProbed lets tests inspect or adjust cached probe entries under lock.
func MutateProbed(dir string, fn func(m map[string]ProbeFound)) {
	probed.Lock()
	defer probed.Unlock()
	fn(probedLocked(dir))
}

func probedLocked(dir string) map[string]ProbeFound {
	path := ProbesPath(dir)
	if probed.m != nil && probed.path == path {
		return probed.m
	}
	probed.m, probed.path = map[string]ProbeFound{}, path
	var saved map[string]probeSaved
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &saved) == nil {
		now := time.Now()
		for k, v := range saved {
			if v.Until.After(now) {
				probed.m[k] = ProbeFound{URL: v.URL, Until: v.Until}
			}
		}
	}
	return probed.m
}

func saveProbedLocked(dir string) {
	now := time.Now()
	saved := map[string]probeSaved{}
	for k, v := range probed.m {
		if v.Until.After(now) {
			saved[k] = probeSaved{URL: v.URL, Until: v.Until}
		}
	}
	b, err := json.Marshal(saved)
	if err != nil {
		return
	}
	_ = writeFileAtomic(ProbesPath(dir), b)
}

// ProbeKey builds the persisted lookup key from origins and an already-hashed
// key tag.
func ProbeKey(origins []string, hashedKeyTag string) string {
	return strings.Join(origins, " ") + " " + hashedKeyTag
}

// ForgetProbe deletes the cached probe entry for key in dir.
func ForgetProbe(dir, key string) {
	probed.Lock()
	delete(probedLocked(dir), key)
	saveProbedLocked(dir)
	probed.Unlock()
}

// ProbedURL returns the cached balance URL for key without issuing requests.
func ProbedURL(dir, key string) string {
	probed.Lock()
	defer probed.Unlock()
	return probedLocked(dir)[key].URL
}

// Undetected reports whether key was probed and found to have no balance query
// whose negative cache entry is still valid.
func Undetected(dir, key string) bool {
	probed.Lock()
	defer probed.Unlock()
	f, ok := probedLocked(dir)[key]
	return ok && f.URL == "" && time.Now().Before(f.Until)
}

// NotProbed reports whether host should never be probed for relay balance or
// group-rate APIs (loopback unless ProbeLocal, hosted gateways, or vendor/local
// preset hosts).
func NotProbed(host string, presetHosts map[string]bool, isLoopback func(string) bool) bool {
	host = strings.ToLower(host)
	if !IsProbeLocal() && (isLoopback(host) || strings.HasSuffix(host, ".localhost")) {
		return true
	}
	if slices.Contains(NoProbeHosts, host) {
		return true
	}
	return presetHosts[host]
}

// ProbeOrigins returns deduplicated scheme://host origins from rawURLs
// excluding hosts matched by notProbed.
func ProbeOrigins(rawURLs []string, notProbed func(host string) bool) []string {
	var out []string
	for _, raw := range rawURLs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		if notProbed(u.Hostname()) {
			continue
		}
		o := u.Scheme + "://" + strings.ToLower(u.Host)
		if !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// ProbeBalance probes origins using ProbePaths via ask, caching and persisting
// hits/misses in dir/balance-probes.json.
func ProbeBalance(ctx context.Context, dir, key string, origins []string, ask func(ctx context.Context, rawURL string) (ok bool, statusCode int)) (string, bool) {
	probed.Lock()
	f, seen := probedLocked(dir)[key]
	probed.Unlock()
	if seen && time.Now().Before(f.Until) {
		return f.URL, f.URL != ""
	}
	found, reached, refused := "", false, false
	for _, o := range origins {
		for _, path := range ProbePaths {
			ok, code := ask(ctx, o+path)
			reached = reached || code != 0
			if o+path == f.URL && (code == http.StatusUnauthorized || code == http.StatusForbidden) {
				refused = true
			}
			if ok {
				found = o + path
				break
			}
		}
		if found != "" {
			break
		}
	}
	if ctx.Err() != nil {
		return "", false
	}
	wait := ProbeMissTTL
	switch {
	case found != "":
		wait = ProbeHitTTL
	case f.URL != "" && (refused || !reached):
		found, wait = f.URL, ProbeDownTTL
		if refused {
			wait = ProbeHitTTL
		}
	case !reached:
		wait = ProbeDownTTL
	}
	probed.Lock()
	probedLocked(dir)[key] = ProbeFound{URL: found, Until: time.Now().Add(wait)}
	if wait != ProbeDownTTL {
		saveProbedLocked(dir)
	}
	probed.Unlock()
	return found, found != ""
}

type parsedHost struct{ host, name string }

var hostnames struct {
	sync.Mutex
	m map[string]parsedHost
}

// HostOf returns raw's lowercased host (preserving port), cached per raw URL.
func HostOf(raw string) string { return hostParts(raw).host }

// HostnameOf returns raw's hostname (without port), cached per raw URL.
func HostnameOf(raw string) string { return hostParts(raw).name }

func hostParts(raw string) parsedHost {
	hostnames.Lock()
	h, ok := hostnames.m[raw]
	hostnames.Unlock()
	if ok {
		return h
	}
	if u, err := url.Parse(raw); err == nil {
		h = parsedHost{strings.ToLower(u.Host), u.Hostname()}
	}
	hostnames.Lock()
	if hostnames.m == nil || len(hostnames.m) >= 512 {
		hostnames.m = map[string]parsedHost{}
	}
	hostnames.m[raw] = h
	hostnames.Unlock()
	return h
}
