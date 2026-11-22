package sessions

import (
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Call is one model call as an agent's own session file records it.
type Call struct {
	Time    time.Time `json:"t"`
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	// SourceSession is the Pi file's own ID when its calls are grouped under
	// a different lead session. Session remains the ID shown to the user.
	SourceSession string `json:"source_session,omitempty"`
	Model         string `json:"model"`
	Tokens
	Reasoning int      `json:"reasoning,omitempty"`
	Effort    string   `json:"effort,omitempty"`
	RequestID string   `json:"request_id,omitempty"`
	Upstream  string   `json:"upstream,omitempty"`
	Credits   *float64 `json:"credits,omitempty"`
	Error     string   `json:"error,omitempty"`
	ErrorText string   `json:"error_text,omitempty"`
	TTFT      int64    `json:"ttft_ms,omitempty"`
	Millis    int64    `json:"ms,omitempty"`
	Cwd       string   `json:"cwd,omitempty"`
	File      string   `json:"file,omitempty"`
	From      int64    `json:"from,omitempty"`
	To        int64    `json:"to,omitempty"`
	Msg       string   `json:"msg,omitempty"`
}

// callFile is what one file's read has come to: the calls found in it, and
// what it takes to read on from off.
type callFile struct {
	ContentHash digest
	Size, Mod   int64
	Off         int64
	Head        digest
	HeadSize    int
	Path, Agent string
	Calls       []Call
	Strs        map[string]string
	Session     string
	Pi          *piCarry
}

// Calls reads per-file request shards, separately from the session summaries.
// Only changed files are scanned, and only a bounded number of parses stay in
// memory. Conversation text is read by ContentOf when a detail is opened.
//
// Over a long history a read decodes every shard (#2278: 68k of them, 415
// MB), so callers asking at once share one read of the same files, and only
// one read of every file runs at a time: the Sessions page's requests
// arriving together each held a whole read's calls, and the app grew to
// 85 GB.
func Calls(since time.Time) []Call { return sharedCalls(since) }

type callsKey struct {
	since int64
	zero  bool
}

type callsFlight struct {
	done    chan struct{}
	calls   []Call
	waiters int
}

var (
	callsFlights = struct {
		sync.Mutex
		on map[callsKey]*callsFlight
	}{on: map[callsKey]*callsFlight{}}
	// callsReading holds one read of every file at a time.
	callsReading sync.Mutex
	// readingCalls, in tests, is told each time Calls reads the files.
	readingCalls func()
)

func sharedCalls(since time.Time) []Call {
	key := callsKey{since.UnixNano(), since.IsZero()}
	callsFlights.Lock()
	if fl := callsFlights.on[key]; fl != nil {
		fl.waiters++
		callsFlights.Unlock()
		<-fl.done
		return slices.Clone(fl.calls)
	}
	fl := &callsFlight{done: make(chan struct{})}
	callsFlights.on[key] = fl
	callsFlights.Unlock()
	// Whatever happens to the read, the flight ends and its waiters go on.
	defer func() {
		callsFlights.Lock()
		if callsFlights.on[key] == fl {
			delete(callsFlights.on, key)
		}
		callsFlights.Unlock()
		close(fl.done)
	}()
	func() {
		callsReading.Lock()
		defer callsReading.Unlock()
		if readingCalls != nil {
			readingCalls()
		}
		fl.calls = callsFor(since, "")
	}()
	// none joins once the flight is out of the map, so the count read with
	// that is every waiter
	callsFlights.Lock()
	if callsFlights.on[key] == fl {
		delete(callsFlights.on, key)
	}
	shared := fl.waiters > 0
	callsFlights.Unlock()
	if shared { // the waiters copy fl.calls, so the caller's own is another
		return slices.Clone(fl.calls)
	}
	return fl.calls
}

func callsFor(since time.Time, session string) []Call {
	files := callSources()
	defer putListingBuf(files)
	pruneCalls(files)
	// Prefer the earlier file when Pi session entries are shared.
	sort.Slice(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.Before(files[j].mod)
		}
		return files[i].path < files[j].path
	})
	seen := map[string]bool{}
	capacity := 0
	callsMu.Lock()
	for _, f := range files {
		if since.IsZero() || !f.mod.Before(modOf(since)) {
			capacity += callCounts[f.path]
		}
	}
	callsMu.Unlock()
	if session != "" {
		capacity = 0
	}
	out := make([]Call, 0, capacity)
	for _, f := range files {
		if !since.IsZero() && f.mod.Before(modOf(since)) {
			continue
		}
		st := readCalls(f)
		for _, c := range st.Calls {
			if c.Msg != "" {
				if seen[c.Msg] {
					continue
				}
				seen[c.Msg] = true
			}
			if (since.IsZero() || !c.Time.Before(since)) && (session == "" || c.Session == session) {
				out = append(out, c)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.After(out[j].Time)
		}
		if out[i].File != out[j].File {
			return out[i].File > out[j].File
		}
		return out[i].To > out[j].To
	})
	return out
}

func callSources() []file { return allowed(distinctInto(listingBuf(), piFiles())) }

// headLen is how much of a file's start is kept to know it again.
const headLen = 256

// headOf is the start of a file.
func headOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, headLen)
	n, _ := io.ReadFull(f, b)
	return string(b[:n])
}

// prepareCalls clones the continuation so a published index is never changed.
// owned: old was read from disk for this read alone (loadCalls), so its
// calls are taken as they are rather than copied for st.
func prepareCalls(f file, old *callFile, owned bool) *callFile {
	head := headOf(f.path)
	var st *callFile
	if old != nil && f.size >= old.Size && old.Off <= f.size && sameHead(head, old.Head, old.HeadSize) && old.ContentHash != (digest{}) && prefixHash(f.path, old.Off) == old.ContentHash {
		if owned {
			st = old.cloneState()
		} else {
			st = old.clone()
		}
	} else {
		st = &callFile{Agent: f.agent, Session: sessionOfPath(f.path)}
	}
	st.Head, st.HeadSize, st.Path = headDigest(head), len(head), f.path
	return st
}

func (st *callFile) clone() *callFile {
	c := st.cloneState()
	c.Calls = append([]Call(nil), st.Calls...)
	c.Strs = maps.Clone(st.Strs)
	return c
}

// cloneState copies the parser continuation. It shares the call slice,
// which is safe to append to when the source was just read from disk.
func (st *callFile) cloneState() *callFile {
	c := *st
	if st.Pi != nil {
		p := *st.Pi
		c.Pi = &p
	}
	return &c
}

func (st *callFile) str(s string) string {
	if s == "" {
		return ""
	}
	if st.Strs == nil {
		st.Strs = map[string]string{}
	}
	if v, ok := st.Strs[s]; ok {
		return v
	}
	st.Strs[s] = s
	return s
}

func sessionOfPath(p string) string {
	return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
}

func hashHead(head string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(head))) }
func sameHead(head string, hash digest, size int) bool {
	return size >= 0 && len(head) >= size && headDigest(head[:size]) == hash
}

// prefixHash checks distributed windows of the indexed prefix. Small files
// are checked in full.
// Rewrites outside the sampled windows can go undetected; appends cost at most
// 64 KiB of reads per fingerprint regardless of the session's length.
func prefixHash(path string, n int64) digest {
	f, err := os.Open(path)
	if err != nil {
		return digest{}
	}
	defer f.Close()
	h := sha256.New()
	const window, samples = int64(4096), int64(16)
	// io.CopyN made a 32 KB buffer each call, and each of the 16 samples
	// of a long file: 0.8 GB of a cold start's first 2 minutes.
	buf := hashBufs.Get().(*[window * samples]byte)
	defer hashBufs.Put(buf)
	if n <= window*samples {
		if _, err = io.ReadFull(f, buf[:n]); err != nil {
			return digest{}
		}
		h.Write(buf[:n])
	} else {
		for i := int64(0); i < samples; i++ {
			off := (n - window) * i / (samples - 1)
			// A full window may come back with io.EOF at the file's end.
			if k, _ := f.ReadAt(buf[:window], off); int64(k) < window {
				return digest{}
			}
			h.Write(buf[:window])
		}
	}
	return digest(h.Sum(nil)[:16])
}

var hashBufs = sync.Pool{New: func() any { return new([64 << 10]byte) }}

// CallSource identifies a raw local request log without reading its contents.
type CallSource struct {
	Path, Key, Agent string
	Size             int64
	Modified         time.Time
}

func CallSources() []CallSource {
	files := callSources()
	defer putListingBuf(files)
	return callSourcesOf(files)
}

// listingBufs are listings a read takes and lets go of before it ends,
// kept on a shelf: a sync.Pool, emptied by the collections a poll makes
// about twice a second, had none for most reads (#2278).
var listingBufs shelf[[]file]

func listingBuf() []file {
	if b, ok := listingBufs.take(nil); ok {
		return b[:0]
	}
	return nil
}

func putListingBuf(fs []file) {
	clear(fs[:cap(fs)]) // its files' strings go with the listing
	listingBufs.give(fs[:0], func(h, fs []file) bool { return cap(h) < cap(fs) })
}

func callSourcesOf(fs []file) []CallSource {
	pruneCalls(fs)
	out := make([]CallSource, 0, len(fs))
	for _, f := range fs {
		out = append(out, CallSource{f.path, f.key, f.agent, f.size, f.mod.Time()})
	}
	return out
}

// ReadCallSource returns immutable calls for one source. Independent files can
// be read concurrently; disk IO never holds callsMu.
func ReadCallSource(s CallSource) []Call {
	if s.Agent != "pi" || !Reads(s.Agent) {
		return nil
	}
	st := readCalls(file{path: s.Path, key: s.Key, agent: s.Agent, size: s.Size, mod: modOf(s.Modified)})
	// Requests retains its own compact snapshot. Keeping the expanded parser's
	// calls as well doubles residency, especially for long active sessions. The
	// append-frame shard still carries the continuation for the next read.
	callsMu.Lock()
	// Index eviction can replace the cached snapshot with a shallow copy.
	// Release its rows too, but never evict a newer parse from another reader.
	cached := callCache[s.Path]
	if cached != nil && cached.Size == st.Size && cached.Mod == st.Mod && cached.Off == st.Off && cached.ContentHash == st.ContentHash {
		delete(callCache, s.Path)
		for i, p := range callOrder {
			if p == s.Path {
				callOrder = append(callOrder[:i], callOrder[i+1:]...)
				break
			}
		}
	}
	callsMu.Unlock()
	return st.Calls
}
