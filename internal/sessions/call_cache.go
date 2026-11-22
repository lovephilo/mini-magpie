package sessions

// Request metadata uses checksummed append-only frames. A growing session saves
// only new/changed calls and its parser continuation. Corrupt shards rebuild
// from source. Sessions summaries never load these files.

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"hash/crc32"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// CallCacheVersion identifies the Pi call shard format and the derived usage indexes.
const callCacheVersion = "calls-v17"

func CallCacheVersion() string { return callCacheVersion }

const maxKeptCalls = 131072
const maxKeptFiles = 64

var callsMu sync.Mutex
var callIO [64]sync.Mutex
var callGeneration uint64
var callCache = map[string]*callFile{}
var callCounts = map[string]int{} // small allocation hints, never call records
var callOrder []string
var callRoot string

// callSwept is when pruneCalls last looked for shards no session file
// names any more. Every Requests page lists the sources, and reading a
// folder of ~16k shards and hashing every path each time was a tenth of
// a warm page (#3493). The shard of a file read here goes as soon as the
// file does; any other is left for a minute at most.
var callSwept time.Time

const callSweepEvery = time.Minute

func callCacheDir() string             { return filepath.Join(filepath.Dir(CachePath()), callCacheVersion) }
func callCachePath(path string) string { return filepath.Join(callCacheDir(), hashHead(path)+".gob") }

func resetCalls() {
	callsMu.Lock()
	defer callsMu.Unlock()
	callCache, callOrder = map[string]*callFile{}, nil
	callCounts = map[string]int{}
	callRoot = ""
	callSwept = time.Time{}
	callGeneration++
}

func pruneCalls(files []file) {
	root := callCacheDir()
	callsMu.Lock()
	moved := callRoot != root
	if moved {
		callGeneration++
		callCache, callOrder, callRoot = map[string]*callFile{}, nil, root
		callCounts = map[string]int{}
	}
	on := pathSet()
	defer putPathSet(on)
	for _, f := range files {
		on[f.path] = struct{}{}
	}
	order := callOrder[:0]
	for _, path := range callOrder {
		if _, ok := on[path]; ok {
			order = append(order, path)
		} else {
			delete(callCache, path)
		}
	}
	callOrder = order
	gone := false
	for path := range callCounts {
		if _, ok := on[path]; !ok {
			delete(callCounts, path)
			gone = true
		}
	}
	// a session file read here and gone since takes its shard with it now
	sweep := moved || gone || time.Since(callSwept) >= callSweepEvery
	if sweep {
		callSwept = time.Now()
	}
	callsMu.Unlock()
	if moved {
		// an older version's shards are never read again
		olds, _ := filepath.Glob(filepath.Join(filepath.Dir(root), "calls-v*"))
		for _, old := range olds {
			if old != root {
				_ = os.RemoveAll(old)
			}
		}
	}
	if !sweep {
		return
	}
	// IO never holds the metadata lock. A grace period protects live writers.
	shards := make(map[string]bool, len(files))
	for _, f := range files {
		shards[hashHead(f.path)+".gob"] = true
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		orphan := strings.HasSuffix(e.Name(), ".gob") && !shards[e.Name()]
		if strings.HasPrefix(e.Name(), "calls-") && strings.HasSuffix(e.Name(), ".tmp") {
			if st, err := e.Info(); err == nil && time.Since(st.ModTime()) > time.Hour {
				orphan = true
			}
		}
		if orphan {
			_ = os.Remove(filepath.Join(root, e.Name()))
		}
	}
}

func keepCalls(path string, st *callFile) {
	if callRoot == "" {
		// Bind the first standalone source read to the current cache.
		callRoot = callCacheDir()
	}
	callCounts[path] = len(st.Calls)
	delete(callCache, path)
	order := callOrder[:0]
	for _, p := range callOrder {
		if p != path {
			order = append(order, p)
		}
	}
	callOrder = order
	if len(st.Calls) > maxKeptCalls {
		return
	}
	n := len(st.Calls)
	for _, s := range callCache {
		n += len(s.Calls)
	}
	for len(callOrder) > 0 && (n > maxKeptCalls || len(callOrder) >= maxKeptFiles) {
		p := callOrder[0]
		n -= len(callCache[p].Calls)
		delete(callCache, p)
		callOrder = callOrder[1:]
	}
	callCache[path] = st
	callOrder = append(callOrder, path)
}

// callLock is the lock a file's calls are read under, so that two readers
// never read the same file at once.
func callLock(path string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(path))
	return &callIO[h.Sum32()%uint32(len(callIO))]
}

func readCalls(f file) *callFile {
	lock := callLock(f.path)
	lock.Lock()
	defer lock.Unlock()
	callsMu.Lock()
	old, generation := callCache[f.path], callGeneration
	callsMu.Unlock()
	owned := false
	if old == nil {
		old = loadCalls(f)
		owned = true
	}
	if old != nil && old.Size == f.size && old.Mod == f.mod.UnixNano() {
		callsMu.Lock()
		if generation == callGeneration {
			keepCalls(f.path, old)
		}
		callsMu.Unlock()
		return old
	}
	// a file to read: few at once while only the warm-up asks (quiet.go)
	defer readSlot()()
	defer readBegin()()
	if old != nil && old.Pi == nil {
		old = nil
	}
	st := prepareCalls(f, old, owned)
	continued := old != nil && st.Off == old.Off && st.Off > 0
	start := 0
	if continued {
		start = len(old.Calls)
	}
	if st.Off == 0 {
		piCallsBegin(st, f)
	}
	off, err := scanAt(f.path, st.Off, nil, func(b []byte, _, _ int64) bool {
		readPiCallLine(st, b)
		return true
	})
	if err == nil {
		st.Off, st.Size, st.Mod = off, f.size, f.mod.UnixNano()
		st.ContentHash = prefixHash(f.path, off)
		writeCalls(st, start, continued)
	}

	callsMu.Lock()
	if generation == callGeneration {
		keepCalls(f.path, st)
	}
	callsMu.Unlock()
	return st
}

type callPatch struct {
	Index         int
	Call          Call
	Text          [9]uint32
	SourceSession uint32
}
type callFrame struct {
	State   callDiskState
	Strings []string
	Patches []callPatch
	// More: the frames after it, up to one without More, are one write's
	// (framePatches); a file ending in one was cut off mid-write
	More bool
	// Calls is how many calls the file holds after this write's frames,
	// to make room for them all at the first
	Calls int
}

// framePatches is the most patches one frame holds. A write was one frame
// whatever its size, and a frame is decoded whole: a Codex session of 52k
// calls was one 8 MB frame, and reading it allocated ~100 MB and held ~70 MB
// at once (24 MB of patches beside the calls made of them), the largest
// part of the peak a start after an update reached in rebuilding the
// Requests cache (#3493). A write is cut into frames of this many, read one
// after another into the same buffers.
const framePatches = 2048

// Disk state contains only scalar continuation metadata. Even a nil runtime
// index makes gob emit its recursive type descriptors in every append frame.
// Keep those types entirely outside the wire schema.
type callDiskState struct {
	ContentHash    string
	Size, Mod, Off int64
	Head           string
	HeadSize       int
	Path, Agent    string
	Session        string
	// Pi's carry (piCarry), flat: PiOn when there is one
	PiOn, PiHeader      bool
	PiCwd               string
	PiSince             time.Time
	PiProvider, PiModel string
	PiSourceSession     string
}

func diskCallState(s *callFile) callDiskState {
	d := callDiskState{ContentHash: s.ContentHash.String(), Size: s.Size, Mod: s.Mod, Off: s.Off, Head: s.Head.String(), HeadSize: s.HeadSize,
		Path: s.Path, Agent: s.Agent, Session: s.Session}
	if p := s.Pi; p != nil {
		d.PiOn, d.PiHeader, d.PiCwd, d.PiSince, d.PiProvider, d.PiModel = true, p.Header, p.Cwd, p.Since, p.Provider, p.Model
		d.PiSourceSession = p.SourceSession
	}
	return d
}
func (s callDiskState) restore() *callFile {
	st := &callFile{ContentHash: parseDigest(s.ContentHash), Size: s.Size, Mod: s.Mod, Off: s.Off,
		Head: parseDigest(s.Head), HeadSize: s.HeadSize, Path: s.Path, Agent: s.Agent, Session: s.Session}
	if s.PiOn {
		st.Pi = &piCarry{Header: s.PiHeader, Cwd: s.PiCwd, Since: s.PiSince, Provider: s.PiProvider, Model: s.PiModel, SourceSession: s.PiSourceSession}
	}
	return st
}

func callText(c *Call) [9]*string {
	return [9]*string{&c.Agent, &c.Session, &c.Model, &c.Effort, &c.Cwd, &c.Upstream, &c.Error, &c.ErrorText, &c.File}
}

// frameBuffer is what loadCalls reads a shard's frames into, kept between
// shards: a cold Requests build reads every one of ~15.6k, and a new
// buffer, slice of patches and slice of strings for each frame came to
// ~400 MB of it (#3493). Nothing read out of a frame points into these:
// gob copies every string and byte slice out of its input, and a patch's
// call is copied into the file's calls.
type frameBuffer struct {
	data []byte
	f    callFrame
}

var frameBuffers = sync.Pool{New: func() any { return new(frameBuffer) }}

// frame is k's frame emptied for the next to be decoded into it. gob
// leaves out a field of the zero value and leaves the field it decodes
// into as it was, so a patch or string is cleared from the last frame,
// not only cut off: a reused slice is decoded into in place.
func (k *frameBuffer) frame() *callFrame {
	clear(k.f.Patches)
	clear(k.f.Strings)
	k.f = callFrame{Strings: k.f.Strings[:0], Patches: k.f.Patches[:0]}
	return &k.f
}

func loadCalls(f file) *callFile {
	in, err := os.Open(callCachePath(f.path))
	if err != nil {
		return nil
	}
	defer in.Close()
	k := frameBuffers.Get().(*frameBuffer)
	defer func() {
		k.frame() // the pool holds no file's strings
		frameBuffers.Put(k)
	}()
	var st *callFile
	var calls []Call
	var more bool
	for {
		var header [8]byte
		_, err = io.ReadFull(in, header[:])
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		size := binary.LittleEndian.Uint32(header[:4])
		if size == 0 || size > 256<<20 {
			return nil
		}
		data := k.data[:0]
		if cap(data) < int(size) {
			data = make([]byte, int(size))
		}
		data = data[:size]
		k.data = data
		if _, err = io.ReadFull(in, data); err != nil || crc32.ChecksumIEEE(data) != binary.LittleEndian.Uint32(header[4:]) {
			return nil
		}
		frame := k.frame()
		if decodeFrame(data, frame) != nil || frame.State.Path != f.path || frame.State.Agent != f.agent {
			return nil
		}
		if st != nil && frame.State.Off < st.Off {
			return nil
		}
		more = frame.More
		// room for the write's calls at once (its frames' Calls; an older
		// frame's patches, mostly new calls), rather than append's
		// doublings, which a warm start paid ~500 MB for across every
		// cached file
		calls = slices.Grow(calls, max(len(frame.Patches), frame.Calls-len(calls)))
		for _, p := range frame.Patches {
			if p.Index < 0 || p.Index > len(calls) {
				return nil
			}
			for i, field := range callText(&p.Call) {
				if int(p.Text[i]) >= len(frame.Strings) {
					return nil
				}
				*field = frame.Strings[p.Text[i]]
			}
			if int(p.SourceSession) >= len(frame.Strings) {
				return nil
			}
			p.Call.SourceSession = frame.Strings[p.SourceSession]
			p.Call.File = f.path
			if p.Index == len(calls) {
				calls = append(calls, p.Call)
			} else {
				calls[p.Index] = p.Call
			}

		}
		st = frame.State.restore()
	}
	if st == nil || more {
		return nil
	}
	st.Calls = calls
	return st
}

// framePatchBufs holds the patches writeCalls makes a frame of, for the
// next frame and the next file's write: each frame grew its own up to
// framePatches, ~1 GB of a first start's 21 GB history (#2278). A frame
// holds no more than framePatches, so a kept one is at most ~1 MB.
var framePatchBufs = sync.Pool{New: func() any { return new([]callPatch) }}

// frameBytes holds one frame's bytes as writeCalls writes it, for the
// next frame and the next write: a write was held whole before any of it
// went to the file, grown by doublings to its size (~120 MB of a first
// start's writes, and a 52k-call session held 8 MB at once), where one
// frame is at most ~1 MB.
var frameBytes = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func writeCalls(st *callFile, start int, appendOnly bool) {
	dir := callCacheDir()
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	var out *os.File
	var err error
	if appendOnly {
		out, err = os.OpenFile(callCachePath(st.Path), os.O_WRONLY|os.O_APPEND, 0600)
		if errors.Is(err, fs.ErrNotExist) {
			// kept in a pack (call_pack.go), which is never appended to:
			// the calls are written whole to a shard of their own, which
			// is read before the pack
			start, appendOnly = 0, false
		}
	}
	if !appendOnly {
		out, err = os.CreateTemp(dir, "calls-*.tmp")
	}
	if err != nil {
		return
	}
	if !appendOnly {
		defer os.Remove(out.Name())
	}
	ok := encodeCalls(out, st, start)
	if closeErr := out.Close(); ok && closeErr == nil && !appendOnly {
		_ = os.Rename(out.Name(), callCachePath(st.Path))
	}
}

// encodeCalls writes the calls from start to out as frames, and says whether every frame was written.
func encodeCalls(out io.Writer, st *callFile, start int) bool {
	state := diskCallState(st)
	data := frameBytes.Get().(*bytes.Buffer)
	defer func() {
		if data.Cap() <= 4<<20 {
			data.Reset()
			frameBytes.Put(data)
		}
	}()
	var frame callFrame
	var dict map[string]uint32
	var header [8]byte
	ok := true
	// flush writes the frame to out, its header in front
	flush := func(more bool) {
		frame.More = more
		data.Reset()
		data.Write(header[:])
		if gob.NewEncoder(data).Encode(frame) != nil {
			ok = false
			return
		}
		b := data.Bytes()
		binary.LittleEndian.PutUint32(b, uint32(len(b)-len(header)))
		binary.LittleEndian.PutUint32(b[4:], crc32.ChecksumIEEE(b[len(header):]))
		if _, err := out.Write(b); err != nil {
			ok = false
		}
	}
	patches := framePatchBufs.Get().(*[]callPatch)
	defer func() {
		clear(frame.Patches[:cap(frame.Patches)]) // nothing of st is kept in the pool
		*patches = frame.Patches[:0]
		framePatchBufs.Put(patches)
	}()
	// room for the first frame's patches at once: the pool is empty after
	// a collection, and append's doublings to framePatches were ~150 MB
	// of a first start's writes
	n := len(st.Calls) - start
	frame.Patches = slices.Grow((*patches)[:0], min(n, framePatches))
	begin := func() {
		frame = callFrame{State: state, Strings: []string{""}, Calls: len(st.Calls), Patches: frame.Patches[:0]}
		dict = map[string]uint32{"": 0}
	}
	begin()
	add := func(i int) {
		if !ok {
			return
		}
		if len(frame.Patches) == framePatches {
			if flush(true); !ok {
				return
			}
			begin()
		}
		p := callPatch{Index: i, Call: st.Calls[i]}
		p.Call.File = ""
		if id, ok := dict[p.Call.SourceSession]; ok {
			p.SourceSession = id
		} else {
			p.SourceSession = uint32(len(frame.Strings))
			dict[p.Call.SourceSession] = p.SourceSession
			frame.Strings = append(frame.Strings, p.Call.SourceSession)
		}
		p.Call.SourceSession = ""
		for j, field := range callText(&p.Call) {
			id, ok := dict[*field]
			if !ok {
				id = uint32(len(frame.Strings))
				dict[*field] = id
				frame.Strings = append(frame.Strings, *field)
			}
			p.Text[j] = id
			*field = ""
		}
		frame.Patches = append(frame.Patches, p)
	}
	for i := start; i < len(st.Calls); i++ {
		add(i)
	}
	if ok {
		flush(false)
	}
	return ok
}
