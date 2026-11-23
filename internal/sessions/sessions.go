// Package sessions reads Pi sessions and projects recorded gateway sessions.
// Native sessions include token totals, cost and a resume command.
//
// The files grow long (hundreds of MB), so each one's parse is kept by path,
// size and time, and a file that only grew is read on from where it was left.
// The parses are kept on disk too, in magpie's cache folder.
package sessions

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Tokens is a count of tokens. Input excludes what was read from cache.
type Tokens struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
	// CacheWrite1h is how many of CacheWrite were written to be kept for an
	// hour, where the agent says (Claude Code's cache_creation)
	CacheWrite1h int `json:"cache_write_1h,omitempty"`
}

func (t *Tokens) add(u Tokens) {
	t.Input += u.Input
	t.Output += u.Output
	t.CacheRead += u.CacheRead
	t.CacheWrite += u.CacheWrite
	t.CacheWrite1h += u.CacheWrite1h
}

func (t Tokens) zero() bool { return t == Tokens{} }

// Model is one model's share of a session.
type Model struct {
	Model string `json:"model"`
	Tokens
	Cost   float64 `json:"cost"`
	Priced bool    `json:"priced"`
}

// Session is one agent session.
type Session struct {
	ReadOnly bool `json:"read_only,omitempty"`
	// Gateway: seen only through magpie's gateway, with no file of the
	// agent's on this computer (external.go)
	Gateway       bool      `json:"gateway,omitempty"`
	Agent         string    `json:"agent"` // magpie agent id
	ID            string    `json:"id"`
	Cwd           string    `json:"cwd"`
	Title         string    `json:"title"` // the name it was given, else the agent's own title, else the first prompt
	Start         time.Time `json:"start"`
	Last          time.Time `json:"last"`
	Role          string    `json:"role,omitempty"`
	ParentSession string    `json:"parent_session,omitempty"`
	RootSession   string    `json:"root_session,omitempty"`
	Models        []Model   `json:"models"`
	Tokens
	Cost     float64 `json:"cost"`     // USD at the effective price, for the priced models
	Unpriced int     `json:"unpriced"` // models that spent tokens but have no known price
	Resume   string  `json:"resume"`   // the command that picks the session up again
	Path     string  `json:"path"`     // its (main) file
	// Transcript says its conversation can be read (TranscriptOf)
	Transcript bool `json:"transcript,omitempty"`
	// Subagents are the conversations its agent started inside it, each
	// read with SubagentTranscript (subagents.go)
	Subagents []Subagent `json:"subagents,omitempty"`
	// Subs are its Pi subagents' session IDs. Their tokens count here.
	Subs []string `json:"-"`
}

// PriceOf is the effective price of a model as a session names it, at the
// settings given. Tests swap it; the settings are the ones the listing read,
// so a swapped one prices against the same copy as the default does.
var PriceOf = priceOf

// Limit is how many sessions, the latest by last activity, List reads when
// the caller asks for no particular number. traceRecentFiles sizes the
// window gateway attribution is judged over by it too, so it is not raised
// to make a listing longer: a caller that wants more asks for more.
const Limit = 200

// All is what a listing that means every session asks List for: the count a
// page or a command shows beside the list is taken from every session, so
// the list has to be as long as the count, and this is long past any history
// a computer has. Limit stays what it is because traceRecentFiles sizes
// gateway attribution by it.
const All = 5000

// state is what one file's parse has come to, enough to read on from Off.
type state struct {
	// the agent whose file it is, for its parseVersions
	Agent       string        `json:"agent,omitempty"`
	parsePath   string        // the file read, used to associate Pi subagent results
	Head        digest        `json:"head,omitzero"`
	HeadSize    int32         `json:"head_size,omitempty"`
	ContentHash digest        `json:"content_hash,omitzero"`
	Size        int64         `json:"size"`
	Mod         int64         `json:"mod"` // unix nanoseconds
	Off         int64         `json:"off"` // after the last whole line read
	ID          string        `json:"id,omitempty"`
	Cwd         string        `json:"cwd,omitempty"`
	Title       string        `json:"title,omitempty"`
	Start       time.Time     `json:"start"`
	Last        time.Time     `json:"last"`
	Models      named[Tokens] `json:"models,omitempty"`
	// Days is Models again, split by the local date each message was
	// written on: a session that runs past midnight counts on both days.
	Days  named[*day] `json:"days,omitempty"`
	Model string      `json:"model,omitempty"`
	// what few files have, nil for a file with none of it (StateMore)
	*StateMore
}

// StateMore is what only some files' state has. A history's every file is
// kept parsed, and these fields were ~330 of each state's 760 bytes, held
// empty by nearly all of them: ~6 MB of 18k files' states (#2278). It is
// embedded so the cache's JSON keeps its keys; a read through a state goes
// through more() and a write through own(), as a nil one has no fields.
type StateMore struct {
	Named string `json:"named,omitempty"`
	First string `json:"first,omitempty"`
	// Since is when a Pi session was forked. Earlier lines belong to its parent.
	Since time.Time `json:"since,omitzero"`
}

// noMore is what more gives for a state with none: read, never written.
var noMore StateMore

// more is s's StateMore to read: an empty one when s has none.
func (s *state) more() *StateMore {
	if s.StateMore != nil {
		return s.StateMore
	}
	return &noMore
}

// own is s's StateMore to write, made when s has none.
func (s *state) own() *StateMore {
	if s.StateMore == nil {
		s.StateMore = &StateMore{}
	}
	return s.StateMore
}

// moreOf is m to embed in a state: nil when it holds nothing.
func moreOf(m StateMore) *StateMore {
	if m.zero() {
		return nil
	}
	return &m
}

// zero: m holds nothing a state would keep (TestStateMoreZeroKnowsEveryField).
func (m *StateMore) zero() bool {
	return m == nil || (m.Named == "" && m.First == "" && m.Since.IsZero())
}

// day is one local date's share of a file: tokens by model, and the time
// the session was at work on it.
type day struct {
	Models named[Tokens] `json:"m,omitempty"`
	// Active is milliseconds of work: the gaps between one line and the
	// next, each counted when shorter than idleGap and put on the later
	// line's day. A longer pause (lunch, the night, a session picked up
	// again next week) counts nothing. A subagent's file counts none, as
	// it runs while its session's own file goes on.
	Active int64 `json:"a,omitempty"`
	// Hours is Active again, by the local hour of the day it was put on
	// (only the hours that have some, or none; 24 numbers in the cache)
	Hours hours `json:"h,omitempty"`
	// Prompts are the messages typed in the session's own file, Replies
	// the agent's messages back (Claude Code's, Codex's, Pi's and omp's)
	Prompts int `json:"u,omitempty"`
	Replies int `json:"r,omitempty"`
	// Tools are the tool calls made, by the tool's name, and Skills the
	// skills called up, by the skill's (subagents' files included)
	Tools  named[int] `json:"t,omitempty"`
	Skills named[int] `json:"k,omitempty"`
}

// routerSkill is the one skill magpie's skill router gives an agent
// (library.RouterSkill). Calling it up only lists the skills behind it,
// and the one the agent then reads is counted (routedSkill), so it isn't
// counted as a skill of its own: every routed use would be counted twice.
const routerSkill = "magpie-skills"

// tool counts a call of a tool, and of a skill when it calls one up; a
// skill called up with no tool (Pi's /skill:name) has no name.
func (s *state) tool(at time.Time, name, skill string) {
	if skill == routerSkill {
		skill = ""
	}
	if name == "" && skill == "" {
		return
	}
	d := s.day(dateOf(at))
	if name != "" {
		*d.Tools.at(name)++
	}
	if skill != "" {
		*d.Skills.at(skill)++
	}
}

// idleGap is the longest pause between two lines still counted as work.
const idleGap = 5 * time.Minute

// dateOf is the local date of a time, "" for none.
func dateOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(time.DateOnly)
}

func (s *state) day(date string) *day {
	d := s.Days.at(date)
	if *d == nil {
		*d = &day{}
	}
	return *d
}

// use counts a model's tokens, spent on a date.
func (s *state) use(date, model string, t Tokens) {
	if t.zero() {
		return
	}
	s.Models.at(model).add(t)
	s.day(date).Models.at(model).add(t)
}

// saw notes the time of a line and, in a session's own file, the work
// since the line before.
func (s *state) saw(t time.Time, main bool) {
	if t.IsZero() {
		return
	}
	if s.Start.IsZero() || t.Before(s.Start) {
		s.Start = t
	}
	if t.After(s.Last) {
		if gap := t.Sub(s.Last); main && !s.Last.IsZero() && gap < idleGap {
			d := s.day(dateOf(t))
			d.Active += gap.Milliseconds()
			d.Hours.add(t.In(time.Local).Hour(), gap.Milliseconds())
		}
		s.Last = t
	}
}

func (s *state) clone() *state {
	c := *s
	c.Models = slices.Clone(s.Models)
	if s.StateMore != nil {
		m := *s.StateMore
		c.StateMore = &m
	}

	c.Days = slices.Clone(s.Days)
	for i, e := range c.Days {
		v := e.v
		d := &day{Active: v.Active, Models: slices.Clone(v.Models), Prompts: v.Prompts, Replies: v.Replies}
		d.Hours = slices.Clone(v.Hours)
		d.Tools, d.Skills = slices.Clone(v.Tools), slices.Clone(v.Skills)
		c.Days[i].v = d
	}
	return &c
}

// file is one session file found on disk. What only some agents' files
// have is in more, so a listing of every rollout copies 96 bytes a file,
// not 232: a Sessions poll copied every agent's list of ~20k files five
// or six times over, ~50 MB a poll.
type file struct {
	agent    string
	key      string // agent:session id — a session may span files
	path     string
	size     int64
	mod      modTime
	main     bool // the session's own file, not a subagent's
	readOnly bool
}

// modTime is a file's modification time in unix nanoseconds, 0 for none:
// a time.Time's 24 bytes made a file 96 bytes where it is now 80, and a
// Sessions poll copies every session file's into several slices (#2278).
type modTime int64

func modOf(t time.Time) modTime {
	if t.IsZero() {
		return 0
	}
	return modTime(t.UnixNano())
}

// Time is s as os.Stat's ModTime has it, the zero time for none.
func (s modTime) Time() time.Time {
	if s == 0 {
		return time.Time{}
	}
	return time.Unix(0, int64(s))
}

// UnixNano is Time().UnixNano(): what a parse kept of the time it was read at.
func (s modTime) UnixNano() int64 {
	if s == 0 {
		return time.Time{}.UnixNano()
	}
	return int64(s)
}

func (s modTime) UnixMilli() int64      { return s.Time().UnixMilli() }
func (s modTime) IsZero() bool          { return s == 0 }
func (s modTime) After(t modTime) bool  { return s > t }
func (s modTime) Before(t modTime) bool { return s < t }
func (s modTime) Equal(t modTime) bool  { return s == t }
func (s modTime) Compare(t modTime) int { return cmp.Compare(s, t) }

// byKey groups the files keep takes by session, each group in the files'
// order. The groups are cut from one copy of the kept files rather than
// grown an append at a time: a file is a few hundred bytes, and a Sessions
// poll grouped every one of ~16k files three times, ~150 MB in eight polls.
// A nil keep takes every file.
func byKey(files []file, keep func(*file) bool) map[string][]file {
	count := map[string]int{}
	n := 0
	for i := range files {
		if keep == nil || keep(&files[i]) {
			count[files[i].key]++
			n++
		}
	}
	kept := make([]file, n)
	groups := make(map[string][]file, len(count))
	at := 0
	for k, c := range count {
		groups[k] = kept[at : at : at+c]
		at += c
	}
	for i := range files {
		if f := &files[i]; keep == nil || keep(f) {
			groups[f.key] = append(groups[f.key], *f)
		}
	}
	return groups
}

func stat(f *file) bool {
	fi, err := os.Stat(f.path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f.size, f.mod = fi.Size(), modOf(fi.ModTime())
	return true
}

// ResumeNow returns the resume command for a listed session.
func ResumeNow(s Session) string { return s.Resume }

// allFiles returns the Pi session files.
// filesHook, when a test sets it, runs on each pass over every agent's
// files.
var filesHook func()

func allFiles() []file { return allFilesWith(&allKept[0]) }

func allFilesForTitles() []file { return allFilesWith(&allKept[1]) }

func allFilesWith(kept *filesKept) []file {
	if filesHook != nil {
		filesHook()
	}
	return allowed(kept.distinct(piFiles()))
}

// distinctOf is lists one after another with each path kept once, the
// first time it is listed (distinctPaths), in one slice and one set made
// at their size: a file is ~200 bytes, and the call files were copied and
// a set of them made once, then copied and a set made again with the
// other agents' (allFiles, callSources), ~10 MB on each of a poll's
// several passes over ~34k sessions (#2278).
func distinctOf(lists ...[]file) []file {
	n := 0
	for _, fs := range lists {
		n += len(fs)
	}
	return distinctInto(make([]file, 0, n), lists...)
}

// distinctInto is distinctOf appended to out.
func distinctInto(out []file, lists ...[]file) []file {
	seen := pathSet()
	defer putPathSet(seen)
	for _, fs := range lists {
		for _, f := range fs {
			if _, ok := seen[f.path]; !ok {
				seen[f.path] = struct{}{}
				out = append(out, f)
			}
		}
	}
	return out
}

// pathSets are sets of paths made for one pass over a listing and given
// back after it: a set of every session file's path, made new on each of
// a poll's several passes (distinctOf, refresh, pruneCalls), was ~100 MB
// of what a minute of polls allocated over ~34k files (#2278). A set
// keeps its room when cleared. They are kept on a shelf: a poll collects
// garbage about twice a second, which emptied a sync.Pool of them before
// the next pass.
var pathSets shelf[map[string]struct{}]

func pathSet() map[string]struct{} {
	if m, ok := pathSets.take(nil); ok {
		return m
	}
	return map[string]struct{}{}
}

func putPathSet(m map[string]struct{}) {
	clear(m)
	pathSets.give(m, nil)
}

// Dirs are the folders Pi sessions are read from on this computer.
func Dirs() []string {
	if ownOff() {
		return nil
	}
	if _, err := os.Stat(PiDir()); err == nil {
		return []string{PiDir()}
	}
	return nil
}

var (
	// storeMu keeps the reads of the sessions apart from the changes made
	// to their files (Delete, a provider move, a project relocation): a
	// read takes it shared, so reads never wait on one another, and a
	// change alone. The store handles they share live as long as their last
	// user (useDBs), not as long as the read that opened them.
	storeMu sync.RWMutex
	mu      sync.Mutex
	cache   map[string]*state // path → parse
	// parsing holds the files a refresh is reading now, each closed when
	// its parse is in the cache: another reader serves the parse kept of
	// such a file rather than reading it a second time, and waits only for
	// one it has no parse of yet (#2776: the start's warm-up held every
	// page for its whole read)
	parsing         = map[string]chan struct{}{}
	loaded          bool
	cacheGeneration uint64
	// the zone the parses in memory date their days in
	cacheZone string
)

// CachePath is where the parses are kept between runs.

func CachePath() string { return filepath.Join(filepath.Dir(catalog.CachePath()), "sessions.json") }

// cacheVersion identifies the layout of the disposable session summary cache.
const cacheVersion = 30

var parseVersions = map[string]int{"pi": 1}

type cacheFile struct {
	Version int    `json:"version"`
	Zone    string `json:"zone"` // the time zone its days are dates in
	// Parsers is parseVersions as the parses were made
	Parsers map[string]int    `json:"parsers,omitempty"`
	Files   map[string]*state `json:"files"`
}

// zone tells time zones apart well enough for the days kept by date: their
// offsets in winter and in summer. Moved to another, the files are read again.
func zone() string {
	y := time.Now().Year()
	_, w := time.Date(y, 1, 1, 0, 0, 0, 0, time.Local).Zone()
	_, s := time.Date(y, 7, 1, 0, 0, 0, 0, time.Local).Zone()
	return strconv.Itoa(w) + "/" + strconv.Itoa(s)
}

func loadCache() {
	cacheUsed()
	z := zone()
	if loaded && z == cacheZone {
		return
	}
	loaded, cacheZone = true, z
	cacheGeneration++
	cache = map[string]*state{}
	saved() // the kept file as the last save left it
	if b, done, err := readCacheFile(CachePath()); err == nil {
		files, ok := decodeCache(b, z)
		old := !isBinaryCache(b)
		done()
		if ok {
			cache = files
			if old {
				// an older magpie's JSON: written again in the binary
				// form, or it stays JSON until a file changes
				saveCache()
			}
		}
	}
}

// saveCache keeps the parses on disk. Writing the whole index (tens of MB
// for a long history) takes a second or more, so it is done behind the
// request: the parses in the cache are never changed once put there (a new
// parse starts from a clone), so a copy of the map is a snapshot; saves in a
// row are folded into the latest, and one is written saveGap after the
// last at the soonest.
func saveCache() { saveCacheWithin(saveGap) }

// saveCacheWithin is saveCache written gap after the last save at the
// soonest; saves folded into one wait the shortest gap any of them asked.
func saveCacheWithin(gap time.Duration) {
	snap := save{cacheFile{Version: cacheVersion, Zone: zone(), Parsers: parseVersions, Files: savable()}, CachePath()}
	saving.Lock()
	defer saving.Unlock()
	if saving.next == nil || gap < saving.gap {
		saving.gap = gap
	}
	saving.next = &snap
	if saving.running {
		if gap < saveGap {
			select { // a save waiting out a longer gap looks again
			case saveNow <- struct{}{}:
			default:
			}
		}
		return
	}
	saving.running = true
	go func() {
		for {
			saving.Lock()
			wait := saving.gap - time.Since(saving.wrote)
			if saving.hurry {
				wait = 0
			}
			saving.Unlock()
			if wait > 0 {
				select {
				case <-time.After(wait):
				case <-saveNow:
					continue // hurried, or a shorter gap asked: look again
				}
			}
			saving.Lock()
			f := saving.next
			saving.next = nil
			if f == nil {
				saving.running, saving.hurry = false, false
				select { // a Saved's wake-up, unused, cuts no later gap
				case <-saveNow:
				default:
				}
				saving.Broadcast()
				saving.Unlock()
				return
			}
			saving.Unlock()
			writeCache(f)
			saving.Lock()
			saving.wrote = time.Now()
			saving.Unlock()
		}
	}()
}

// saveGap is how long a save waits after the last one written. A Sessions
// or Usage page polls every 15 s, and a live session changes its file
// between any two, so each poll wrote the whole index again: tens of MB
// for a long history, ~20 MB allocated to encode it each time. The index
// only spares the next start a read; what a save not yet written misses is
// read again then. Saved does not wait it out.
var saveGap = time.Minute

// A refresh that reads scanFiles files or more is a scan (a first start, a
// lost or outdated index), not a poll catching up with a live session. Its
// checkpoints wait scanSaveGap, not saveGap, and its last save waits for
// nothing: under saveGap a scan's later checkpoints and its end waited a
// minute after its first checkpoint, and a magpie quit or updated within
// it kept a few hundred of 17,000 files, so each start read 22 GB of
// rollouts again (15 to 28 s before Sessions showed, 70 to 94 s of CPU).
var (
	scanFiles   = 32
	scanSaveGap = 15 * time.Second
)

// saveNow wakes a save waiting out saveGap once saving.hurry is set.
var saveNow = make(chan struct{}, 1)

var saving struct {
	sync.Mutex
	*sync.Cond
	running bool
	next    *save
	gap     time.Duration // the shortest gap the saves folded into next asked
	wrote   time.Time     // when the last save was written
	hurry   bool          // Saved is waiting: no save waits out saveGap
	// failed says the last write didn't reach the disk: the parses in
	// memory are then the only ones, and stay (dropIdleCache)
	failed bool
}

type save struct {
	cacheFile
	path string
}

func init() { saving.Cond = sync.NewCond(&saving.Mutex) }

// Saved waits for the index being saved, so a process about to end leaves
// it on disk.
func Saved() { saved() }

// saved waits for the saves under way, written without their saveGap.
func saved() {
	saving.Lock()
	if saving.running {
		saving.hurry = true
		select {
		case saveNow <- struct{}{}:
		default:
		}
	}
	for saving.running {
		saving.Wait()
	}
	saving.Unlock()
}

// saveHook, when a test sets it, runs before each save is written.
var saveHook func()

func writeCache(c *save) {
	if saveHook != nil {
		saveHook()
	}
	ok := false
	defer func() {
		saving.Lock()
		saving.failed = !ok
		saving.Unlock()
	}()
	dir := filepath.Dir(c.path)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "sessions-*.json")
	if err != nil {
		return
	}
	w := bufio.NewWriterSize(tmp, 1<<20)
	if err = encodeCache(w, c.cacheFile); err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), c.path) != nil {
		os.Remove(tmp.Name())
		return
	}
	ok = true
}

func refresh(want, all []file) {
	var todo, waits []file
	named := false
	for _, f := range want {
		if s := parsed(f.path); s == nil || s.Size != f.size || s.Mod != f.mod.UnixNano() {
			if parsing[f.path] != nil {
				// a refresh is reading it, another or this one (a path
				// listed twice): its last parse stands until that one is
				// in, and one never read is waited for
				if s == nil {
					waits = append(waits, f)
				}
				continue
			}
			// marked as it is taken, so a second listing of the path is
			// not a second job: two jobs shared one entry, and the second
			// publish closed a nil channel (#2932)
			parsing[f.path] = make(chan struct{})
			todo = append(todo, f)
		} else if s.Agent != f.agent && parsing[f.path] == nil {
			n := *s
			n.Agent = f.agent
			cache[f.path] = &n
			named = true
		}
	}
	if len(waits) > 0 {
		defer waitParsing(waits)
	}
	gone := false
	if len(cache) > 0 && all != nil {
		on := pathSet()
		defer putPathSet(on)
		for _, f := range all {
			on[f.path] = struct{}{}
		}
		for p := range cache {
			if _, ok := on[p]; !ok {
				delete(cache, p)
				gone = true
			}
		}
	}
	if len(todo) == 0 {
		if gone || named {
			saveCache()
		}
		return
	}
	// Limit cold-scan workers to the windows that can survive publication.
	// Otherwise a batch of historical files could retain every window until
	// the whole scan finishes.
	// the biggest first, so no long file is left to run on alone at the
	// end; with half the cores (scanReaders)
	sort.Slice(todo, func(i, j int) bool { return todo[i].size-offOf(todo[i]) > todo[j].size-offOf(todo[j]) })
	left := make(map[string]int64, len(todo))
	var total int64
	for _, f := range todo {
		left[f.path] = f.size - offOf(f)
		total += left[f.path]
	}
	progress.start(len(todo), total)
	type job struct {
		f      file
		old    *state
		parsed *state
	}
	jobs := make([]job, len(todo))
	for i, f := range todo {
		jobs[i] = job{f: f, old: parsed(f.path)}
	}
	generation := cacheGeneration
	mu.Unlock()
	ch := make(chan int)
	finished := make(chan int, len(jobs))
	for i := 0; i < min(scanReaders(), len(todo)); i++ {
		go func() {
			for i := range ch {
				j := &jobs[i]
				release := readSlot()
				end := readBegin()
				if parseHook != nil {
					parseHook()
				}
				j.parsed = parse(j.f, j.old)
				end()
				release()
				if j.parsed.Agent != j.f.agent {
					n := *j.parsed // a parser may hand back old, which readers hold
					n.Agent = j.f.agent
					j.parsed = &n
				}
				progress.files.Add(1)
				progress.read.Add(left[j.f.path])
				finished <- i
			}
		}()
	}
	go func() {
		for i := range jobs {
			ch <- i
		}
		close(ch)
	}()
	// publish puts a finished parse in the cache at once, for a reader
	// waiting on it, and lets the file be read again.
	publish := func(i int) {
		j := &jobs[i]
		// A concurrent read may already have published a newer parse.
		if generation == cacheGeneration && parsed(j.f.path) == j.old {
			cache[j.f.path] = j.parsed
		}
		close(parsing[j.f.path])
		delete(parsing, j.f.path)
	}
	// What is read is kept on disk every checkpointEvery, not only at the
	// end: a first read of a long history on a slow disk runs for minutes,
	// and a magpie quit before the end (its CPU full, #1665) kept nothing
	// of it, so the next start read it all again.
	checkpointGap, endGap := saveGap, saveGap
	if len(jobs) >= scanFiles {
		checkpointGap, endGap = min(scanSaveGap, saveGap), 0
	}
	tick := time.NewTicker(checkpointEvery)
	defer tick.Stop()
	unsaved := false
	for n := 0; n < len(jobs); {
		select {
		case i := <-finished:
			mu.Lock()
			publish(i)
			mu.Unlock()
			unsaved = true
			n++
		case <-tick.C:
			if !unsaved {
				continue
			}
			mu.Lock()
			if generation == cacheGeneration {
				saveCacheWithin(checkpointGap)
			}
			mu.Unlock()
			unsaved = false
		}
	}
	mu.Lock()
	progress.finish()
	if generation == cacheGeneration {
		saveCacheWithin(endGap)
	}
}

// waitParsing waits, with mu let go, for the files other refreshes are
// reading, and reads itself any of them that came to nothing (a Reset
// dropped its parse).
func waitParsing(fs []file) {
	for {
		var chans []chan struct{}
		for _, f := range fs {
			if ch := parsing[f.path]; ch != nil {
				chans = append(chans, ch)
			}
		}
		if len(chans) == 0 {
			break
		}
		mu.Unlock()
		for _, ch := range chans {
			<-ch
		}
		mu.Lock()
	}
	var missing []file
	for _, f := range fs {
		if cache[f.path] == nil {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		refresh(missing, nil)
	}
}

// checkpointEvery is how often a long read of changed files keeps what it
// has read so far on disk.
var checkpointEvery = 5 * time.Second

// parseHook, when a test sets it, runs before each changed file is parsed.
var parseHook func()

// progress is how far the reading of changed files has got, for the page to
// show while it waits: files and bytes read of those to read.
var progress indexing

type indexing struct {
	guard       sync.Mutex
	active      int
	on          atomic.Bool
	files, read atomic.Int64
	todo, bytes atomic.Int64
}

func (p *indexing) start(n int, total int64) {
	p.guard.Lock()
	defer p.guard.Unlock()
	if p.active == 0 {
		p.files.Store(0)
		p.read.Store(0)
		p.todo.Store(int64(n))
		p.bytes.Store(total)
	} else {
		p.todo.Add(int64(n))
		p.bytes.Add(total)
	}
	p.active++
	p.on.Store(true)
}

func (p *indexing) finish() {
	p.guard.Lock()
	defer p.guard.Unlock()
	p.active--
	p.on.Store(p.active > 0)
}

// Progress is how far the sessions being read have got; Indexing is false
// when none are.
type Progress struct {
	Indexing bool  `json:"indexing"`
	Files    int64 `json:"files"`
	Done     int64 `json:"done"`
	Bytes    int64 `json:"bytes"`
	Read     int64 `json:"read"`
}

// Indexing is the reading's progress.
func Indexing() Progress {
	p := &progress
	return Progress{Indexing: p.on.Load(), Files: p.todo.Load(), Done: p.files.Load(), Bytes: p.bytes.Load(), Read: min(p.read.Load(), p.bytes.Load())}
}

// offOf is where the parse kept of f left off.
func offOf(f file) int64 {
	if s := cache[f.path]; s != nil && s.Off <= f.size {
		return s.Off
	}
	return 0
}

// pricer looks up the price of each model once, out of one read of the
// settings: a listing names the same handful of models over and over, and
// each of them otherwise read the file and parsed it again. Every model is
// priced against the copy read here, so a listing is one snapshot of the
// prices rather than a reading per row, and a price changed while it is
// read takes effect in the next listing rather than halfway through this
// one.
func pricer() func(string) *catalog.Price {
	prices := map[string]*catalog.Price{}
	s := settings.Load()
	return func(model string) *catalog.Price {
		if p, ok := prices[model]; ok {
			return p
		}
		// held: a model's price looks its provider up among every
		// provider, and with nothing held each look built them all again
		// (~40 MB in 4 minutes of the Sessions page open, a check of every
		// kept price on each 10 s refresh); held, a pass builds them once
		defer provider.Hold()()
		var pp *catalog.Price
		if p, ok := PriceOf(s, model); ok {
			pp = &p
		}
		prices[model] = pp
		return pp
	}
}

// Reset forgets the kept parses, in memory only, and closes the index of
// what was said, so a test's HOME can go.
func Reset() {
	ForgetSaid()
	resetCalls()
	forgetBehind()
	mu.Lock()
	defer mu.Unlock()
	saved()
	cache, loaded = nil, false
	cacheGeneration++
	forgetKeptStats()
	forgetKeptList()
}

// List reads the latest sessions of every agent, the most recently active
// first, at most limit of them (Limit when 0).
func List(limit int) []Session {
	out, _, _ := ListUnless(limit, -1)
	return out
}

// ListUnless is List, and a number for its listing that changes whenever
// the listing is made again: at least once a listing has stood
// listKeptFor. When that number is made, the listing is still the one
// the caller had it with, and no copy of it is given (same). The Sessions
// page asks for every session each 15 s, and an unchanged list was
// copied, rowed, encoded and hashed again, only to answer X-Magpie-Same.
func ListUnless(limit, made int) (out []Session, now int, same bool) {
	// read before the locks: it reads settings.json
	alias := provider.UsageAlias()
	out, now, same = listing(limit, made)
	if alias != nil {
		for i := range out {
			aliasSession(&out[i], alias)
		}
	}
	return out, now, same
}

func listSessions(limit int) []Session {
	out, _, _ := listing(limit, -1)
	return out
}

// listing is the listing at limit, kept or made now, and keptList.made
// for it: none when the kept one is made, the number the caller had.
func listing(limit, made int) ([]Session, int, bool) {
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	files := allFiles()
	refresh(files, files)
	price := pricer()
	if out, ok := keptListing(files, limit, price); ok {
		return out, keptList.made, made > 0 && made == keptList.made
	}
	price = keepListing(files, limit, price)
	groups := byKey(files, nil)
	out := make([]Session, 0, len(groups))
	for _, fs := range groups {
		if s, ok := assemble(fs, price); ok {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	keepList(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, keptList.made, false
}

func sortSessionFiles(fs []file) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].main != fs[j].main {
			return fs[i].main
		}
		return filepath.Base(fs[i].path) < filepath.Base(fs[j].path)
	})
}

// sessionID is a session's id: its key's, or for an agent that writes it
// inside the file (idInFile), what its own file's parse read.
func sessionID(fs []file) string {
	sortSessionFiles(fs)
	id := strings.TrimPrefix(fs[0].key, fs[0].agent+":")
	if fs[0].main {
		if st := cache[fs[0].path]; st != nil && st.ID != "" {
			id = st.ID
		}
	}
	return id
}

// subIDs returns the Pi subagent session IDs represented by the main session.
func subIDs(fs []file, id string) []string {
	var out []string
	for _, f := range fs {
		if f.main {
			continue
		}
		if st := cache[f.path]; st != nil && st.ID != "" && st.ID != id && !slices.Contains(out, st.ID) {
			out = append(out, st.ID)
		}
	}
	return out
}

// assemble puts a session together from its files' parses.
func assemble(fs []file, price func(string) *catalog.Price) (Session, bool) {
	s, ok := assembleListed(fs, price)
	if !ok {
		return s, false
	}
	if !s.ReadOnly {
		s.Resume = resumeFor(s.Cwd, s.Path)
	}
	s.Transcript = readable(s)
	return s, true
}

// assembleListed is assemble without what only a listed session's row shows (how
// to resume it, its subagents): whether List lists the session, and its
// agent, id, title and usage. The stats ask it of every session on each
// poll, and building every session's subagents there read each Claude Code
// subagent's file again (3.5 GB of a live magpie's 6.3 GB of scans).
func assembleListed(fs []file, price func(string) *catalog.Price) (Session, bool) {
	sortSessionFiles(fs)
	s := Session{Agent: fs[0].agent, Path: fs[0].path, Models: []Model{}}
	for _, f := range fs {
		s.ReadOnly = s.ReadOnly || f.readOnly
	}
	s.ID = sessionID(fs)
	s.Subs = subIDs(fs, s.ID)
	var named, first string
	models := map[string]*Model{}
	for _, f := range fs {
		st := cache[f.path]
		if st == nil {
			continue
		}
		if f.main {
			if s.Cwd == "" {
				s.Cwd = st.Cwd
			}
			if s.Title == "" {
				s.Title = st.Title
			}
			if st.more().Named != "" {
				named = st.more().Named
			}
			if first == "" {
				first = st.more().First
			}
		}
		if !st.Start.IsZero() && (s.Start.IsZero() || st.Start.Before(s.Start)) {
			s.Start = st.Start
		}
		if st.Last.After(s.Last) {
			s.Last = st.Last
		}
		for name, t := range st.Models.all() {
			m := models[name]
			if m == nil {
				m = &Model{Model: name}
				models[name] = m
			}
			m.add(t)
		}
	}
	s.Title = cmp.Or(named, s.Title, first)
	// in the models' order: summed in the map's, the cost came out a last
	// digit apart from read to read, and the session's row read as changed
	for _, name := range slices.Sorted(maps.Keys(models)) {
		m := models[name]
		if p := price(m.Model); p != nil {
			// a sum of the session's calls of the model, at its base price:
			// which call went over a long-context tier isn't known here
			m.Cost, m.Priced = p.At(0).CostSplit(m.Input, m.Output, m.CacheRead, m.CacheWrite, m.CacheWrite1h), true
			s.Cost += m.Cost
		} else {
			s.Unpriced++
		}
		s.Tokens.add(m.Tokens)
		s.Models = append(s.Models, *m)
	}
	sort.Slice(s.Models, func(i, j int) bool {
		a, b := s.Models[i], s.Models[j]
		if a.Input+a.Output != b.Input+b.Output {
			return a.Input+a.Output > b.Input+b.Output
		}
		return a.Model < b.Model
	})
	if s.Last.IsZero() {
		s.Last = fs[0].mod.Time()
	}
	if s.Title == "" && s.Tokens.zero() {
		return s, false // nothing was said in it
	}
	return s, true
}

func parse(f file, old *state) *state {
	if f.agent != "pi" {
		return &state{Agent: f.agent, Size: f.size, Mod: f.mod.UnixNano()}
	}
	headBytes := headOf(f.path)
	var s *state
	if old != nil && f.size >= old.Size && old.Off <= f.size && sameHead(headBytes, old.Head, int(old.HeadSize)) && old.ContentHash != (digest{}) && prefixHash(f.path, old.Size) == old.ContentHash {
		s = old.clone()
	} else {
		s = &state{}
	}
	s.Size, s.Mod = f.size, f.mod.UnixNano()
	s.Head, s.HeadSize = headDigest(headBytes), int32(len(headBytes))
	s.ContentHash = prefixHash(f.path, f.size)
	s.Agent, s.parsePath = f.agent, f.path
	line := func(b []byte, _, _ int64) bool {
		piParse(s, b, f.main)
		return true
	}
	off, err := scanAt(f.path, s.Off, nil, line)
	if err == nil {
		s.Off = off
	}
	if s.StateMore.zero() {
		s.StateMore = nil
	}
	return s
}

// maxLine is the longest line looked at; a longer one (an image pasted
// inline) is stepped over.
const maxLine = 32 << 20

// scanHook, when a test sets it, is told where each scan of a file starts.
var scanHook func(path string, off int64)

// scanAt gives fn each line and its byte offsets until fn returns false.
func scanAt(path string, off int64, head func([]byte) bool, fn func(b []byte, start, end int64) bool) (int64, error) {
	if scanHook != nil {
		scanHook(path, off)
	}
	f, err := os.Open(path)
	if err != nil {
		return off, err
	}
	defer f.Close()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return off, err
	}
	r, release := lineReader(f, scanBuffer(f, off))
	defer release()
	var long []byte
	var kept *[]byte // long's buffer, from longLines
	defer func() { giveLong(kept, long) }()
	var n int64 // bytes of the line so far
	skip, seen := false, false
	for {
		chunk, err := r.ReadSlice('\n')
		n += int64(len(chunk))
		if errors.Is(err, bufio.ErrBufferFull) {
			if !seen && head != nil {
				seen = true
				skip = skip || !head(chunk)
			}
			if !skip && len(long) == 0 {
				// gathered in one buffer of the line's own size, not grown a
				// chunk at a time (~5 times the line allocated, #2515)
				if l := lineLen(f, off, maxLine+r.Size()); l > maxLine+r.Size() {
					skip = true
				} else if l > cap(long) {
					kept, long = takeLong(l)
				}
			}
			if skip || len(long)+len(chunk) > maxLine {
				skip, long = true, long[:0]
			} else {
				long = append(long, chunk...)
			}
			continue
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return off, nil
			}
			return off, err
		}
		b := chunk
		if len(long) > 0 {
			long = append(long, chunk...)
			b = long
		}
		if !skip {
			if b = bytes.TrimSpace(b); len(b) > 0 && (seen || head == nil || head(b)) {
				if !fn(b, off, off+n) {
					return off + n, nil
				}
			}
		}
		off += n
		n, skip, seen, long = 0, false, false, long[:0]
	}
}

// longLines keep the buffers scanAt gathers long lines in between scans:
// a line handed out from one is only good until the scan ends, as one
// from its read buffer is.
var longLines sync.Pool

// takeLong is an empty buffer of at least l bytes, from the pool when it
// has one that large (the one a scan had, too small, is let go).
func takeLong(l int) (*[]byte, []byte) {
	if p, ok := longShelf.take(func(p *[]byte) bool { return cap(*p) >= l }); ok {
		return p, (*p)[:0]
	}
	if p, _ := longLines.Get().(*[]byte); p != nil {
		if cap(*p) >= l {
			return p, (*p)[:0]
		}
		longLines.Put(p)
	}
	b := make([]byte, 0, l)
	return &b, b
}

// giveLong gives the buffer long was gathered in back to the pool.
func giveLong(p *[]byte, long []byte) {
	if p == nil {
		return
	}
	*p = long[:cap(long)]
	if poisonReleased {
		for i := range *p {
			(*p)[i] = 0xFF
		}
	}
	*p = (*p)[:0]
	if cap(*p) <= longShelved {
		// kept in place of a smaller one when the shelf is full
		out, kept, swapped := longShelf.give(p, func(h, p *[]byte) bool { return cap(*h) < cap(*p) })
		if !kept {
			longLines.Put(p)
		} else if swapped {
			longLines.Put(out)
		}
		return
	}
	longLines.Put(p)
}

// longShelf keeps long-line buffers up to longShelved bytes across garbage
// collections; a longer one, rare, is left to longLines.
var longShelf shelf[*[]byte]

const longShelved = 4 << 20

// lineLen is the length, its newline included, of the line at off in f,
// read ahead without moving f: 0 when it has no end yet, and past most
// (but no further) for a longer one.
func lineLen(f *os.File, off int64, most int) int {
	buf := make([]byte, 64<<10)
	n := 0
	for n <= most {
		k, err := f.ReadAt(buf, off+int64(n))
		if i := bytes.IndexByte(buf[:k], '\n'); i >= 0 {
			return n + i + 1
		}
		n += k
		if err != nil {
			return 0
		}
	}
	return n
}

// scanBuffer is the read buffer a reader of f needs for what is left of it
// from off: 1 MiB at most, and no more than that rest of a plain file.
// Every line reader of a session file sizes its buffer by it. Every scan
// took 1 MiB, and a start's read of ~4,600 mostly small session files
// (each read again from where it was left) allocated ~9 GB of them, which
// the GC's heap target followed up (#2776). A line longer than the buffer
// (a file grown since) is still read whole, through scanAt's long line.
func scanBuffer(f io.Reader, off int64) int {
	const most, least = 1 << 20, 16 << 10
	if pf, ok := f.(*os.File); ok {
		if info, err := pf.Stat(); err == nil {
			return int(min(most, max(least, info.Size()-off+1)))
		}
	}
	return most
}

// lineReaders keep scanAt's read buffers between scans, one pool per
// power-of-two size from scanBuffer's 16 KiB to its 1 MiB. Every scan
// allocated its own: a live magpie's start read ~3,200 Claude Code subagent
// files for their first lines (ccTask), most over 1 MiB, and with the
// session and call reads scanAt allocated 6.3 GB in 48 minutes, 3.8 GB of
// it these buffers, while ~157 MB was live. A pool keeps about one buffer
// per reader running at once, and lets idle ones go at the next GCs.
var lineReaders [7]sync.Pool

// lineShelves keep a few of each first, across garbage collections.
var lineShelves [7]shelf[*bufio.Reader]

// poisonReleased, set by the tests, fills a buffer given back with 0xFF, so
// a reader that kept a line past its scan reads garbage and fails.
var poisonReleased = false

// lineReader is a reader of f with a buffer of at least size bytes (at
// most 1 MiB); release gives the buffer back. A line handed out from it is
// only good until release: one kept longer is copied.
func lineReader(f io.Reader, size int) (*bufio.Reader, func()) {
	class := 0
	for class < len(lineReaders)-1 && 16<<10<<class < size {
		class++
	}
	r, _ := lineShelves[class].take(nil)
	if r == nil {
		r, _ = lineReaders[class].Get().(*bufio.Reader)
	}
	if r == nil {
		r = bufio.NewReaderSize(nil, 16<<10<<class)
	}
	r.Reset(f)
	return r, func() {
		if poisonReleased {
			r.Reset(poison{})
			r.Peek(r.Size())
		}
		r.Reset(nil)
		if _, kept, _ := lineShelves[class].give(r, nil); !kept {
			lineReaders[class].Put(r)
		}
	}
}

type poison struct{}

func (poison) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 0xFF
	}
	return len(b), nil
}

// lastIndex is bytes.LastIndex(b, key), found going forward. LastIndex
// goes back a byte at a time (Rabin-Karp), and over Claude Code's lines,
// one holding a tool's whole output, it was ~8 s of a first start's CPU
// on a 14 GB history (#2278); Index skips ahead with the CPU's vector
// instructions. The line's tail is looked at first, where Claude Code
// writes the timestamp.
func lastIndex(b, key []byte) int {
	const tail = 1 << 10
	if len(key) == 0 {
		return len(b)
	}
	if len(b) > tail {
		if i := forwardLast(b[len(b)-tail:], key); i >= 0 {
			return len(b) - tail + i
		}
	}
	return forwardLast(b, key)
}

// forwardLast is the last key in b, found by Index from each one before;
// even a 1 KB tail took LastIndex ~1 µs.
func forwardLast(b, key []byte) int {
	last := -1
	for off := 0; off < len(b); {
		i := bytes.Index(b[off:], key)
		if i < 0 {
			break
		}
		last = off + i
		off = last + 1
	}
	return last
}

// tsAt reads the time of a line from its first (or last) "timestamp" key,
// without decoding the rest of it.
func tsAt(b []byte, last bool) time.Time {
	key := []byte(`"timestamp":"`)
	// the first is looked for only when it is the one asked: found before
	// each last one too, it was ~2 s of a first start's CPU (#2278)
	var i int
	if last {
		i = lastIndex(b, key)
	} else {
		i = bytes.Index(b, key)
	}
	if i < 0 {
		return time.Time{}
	}
	rest := b[i+len(key):]
	j := bytes.IndexByte(rest, '"')
	if j < 0 || j > 40 {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, string(rest[:j]))
	return t
}

var tag = lazyre.New(`</?[A-Za-z][\w-]*[^<>]*>`)

// untagged is a message the agent or a harness wrapped in tags, as words.
func untagged(s string) string { return title(tag.ReplaceAllString(s, " ")) }

// title is a prompt made one short line: each run of ASCII white space (as
// regexp's \s) one space, trimmed, and cut at 160 characters. It reads only
// as far as it keeps, and one past: a pasted file as a prompt went through
// a regexp and into runes whole, 0.45 GB of a cold start's first 2 minutes.
func title(s string) string {
	t, _ := titleCut(s)
	return t
}

// titleCut is title(s), and whether words were left past what it kept.
func titleCut(s string) (string, bool) {
	const most = 160
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	b := make([]byte, 0, min(len(s), 4*most))
	n, in, i := 0, false, 0 // runes kept; in a run of \s
	for ; i < len(s) && n < most; i++ {
		switch c := s[i]; c {
		case '\t', '\n', '\f', '\r', ' ':
			if !in {
				b, n, in = append(b, ' '), n+1, true
			}
		default:
			_, w := utf8.DecodeRuneInString(s[i:])
			b, n, in = append(b, s[i:i+w]...), n+1, false
			i += w - 1
		}
	}
	if strings.IndexFunc(s[i:], func(r rune) bool { return !unicode.IsSpace(r) }) < 0 {
		return strings.TrimRightFunc(string(b), unicode.IsSpace), false
	}
	// as []rune made it: each byte not UTF-8 one U+FFFD
	return strings.TrimSpace(string([]rune(string(b)))) + "…", true
}

// ---- pricing ----------------------------------------------------------------

var dated = lazyre.New(`-\d{8}$`)

// priceOf prices a model as a session names it: one through magpie as
// "<provider>/<model>" at the price the gateway counts it at — what the user
// set for that provider and model, else that provider's own list price, else
// its maker's on models.dev — and a bare id only ever at its maker's, which is
// a different question from what one provider charges.
//
// The settings are the ones passed in rather than read here: a listing reads
// them once and prices every model of it against that same copy, so a
// listing is one snapshot of the prices and reads the file once, not once
// per model.
func priceOf(s settings.Settings, model string) (catalog.Price, bool) {
	m := strings.TrimSpace(model)
	if m == "" {
		return catalog.Price{}, false
	}
	if pid, rest, ok := strings.Cut(m, "/"); ok {
		// without a rate window's rate (#2463): a session sums its calls by
		// model, not by time, so the window of the hour it is read in
		// would price all of them at it, and the same session read 3× at
		// the peak and 1× off it
		if pr, ok, _ := provider.BasePriceIn(s, pid, rest); ok {
			return pr, true
		}
	}
	bare := strings.ToLower(m[strings.LastIndexByte(m, '/')+1:])
	// what the user said the model costs from any provider (*/model): the
	// only price a bare id, or one models.dev has stopped listing, can take
	// from them
	if p, ok := s.ModelPrices[provider.AnyPriceKey(bare)]; ok {
		if pr, bad := p.Price(); bad == "" {
			catalog.OneHourFor(bare, &pr)
			return pr, true
		}
	}
	// a Grok id at an effort (grok-4.7-high) at its model's price, and a
	// version spelled with a dot (Copilot's claude-opus-4.6) at its maker's
	// claude-opus-4-6
	for _, id := range []string{bare, dated.ReplaceAllString(bare, ""), provider.PricedName(bare)} {
		if pr, ok := catalog.PricedBy(makers(id), id); ok {
			return pr, true
		}
	}
	return catalog.Price{}, false
}

// makers are the models.dev providers that make a model of this id.
func makers(id string) []string {
	for _, m := range []struct{ prefix, provider string }{
		{"claude", "anthropic"}, {"gpt", "openai"}, {"o1", "openai"}, {"o3", "openai"}, {"o4", "openai"},
		{"codex", "openai"}, {"gemini", "google"}, {"deepseek", "deepseek"}, {"grok", "xai"},
		{"glm", "zai"}, {"kimi", "moonshotai"}, {"qwen", "alibaba"}, {"mistral", "mistral"},
		{"devstral", "mistral"}, {"minimax", "minimax"},
	} {
		if strings.HasPrefix(id, m.prefix) {
			return []string{m.provider}
		}
	}
	return nil
}

// ---- resuming ---------------------------------------------------------------

var safeID = lazyre.New(`^[0-9A-Za-z_-]+$`)

func resumeFor(cwd, path string) string {
	if path == "" || piUnavailable() {
		return ""
	}
	run := "pi --session " + shellQuote(path)
	if cwd == "" {
		return run
	}
	return "cd " + shellQuote(cwd) + " && " + run
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Find is a session by agent and id: a listed one, else one Get finds
// under agent:id. One nothing was said in is found too, as ListAgent lists
// it: the Sessions page shows it, and its conversation, Markdown and
// Terminal open from it as from any other (#2273).
func Find(agent, id string) (Session, bool) {
	alias := provider.UsageAlias()
	s, ok := findListed(agent, id)
	if ok && alias != nil {
		aliasSession(&s, alias)
	}
	return s, ok
}

func findListed(agent, id string) (Session, bool) {
	for _, s := range listSessions(0) {
		if s.Agent == agent && s.ID == id {
			return s, true
		}
	}
	if s, ok, found := get(agent + ":" + id); found && s.ID == id {
		if !ok {
			listed(&s)
		}
		return s, true
	}
	return Session{}, false
}

// Titles returns names for known Pi session keys.
func Titles(keys []string) map[string]string {
	out := map[string]string{}
	if len(keys) == 0 {
		return out
	}
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		want[k] = true
	}
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	files := allFilesForTitles()
	groups := byKey(files, func(f *file) bool { return want[f.key] })
	var fs []file
	for _, f := range files {
		if want[f.key] {
			fs = append(fs, f)
		}
	}
	if len(fs) == 0 {
		return out
	}
	refresh(fs, files)
	price := pricer()
	for k, g := range groups {
		if s, ok := assembleListed(g, price); ok && s.Title != "" {
			out[k] = s.Title
		}
	}
	return out
}

func Get(key string) (Session, bool) {
	alias := provider.UsageAlias()
	s, ok, _ := get(key)
	if ok && alias != nil {
		aliasSession(&s, alias)
	}
	return s, ok
}

func get(key string) (s Session, ok, found bool) {
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	files := allFiles()
	var fs []file
	for _, f := range files {
		if f.key == key {
			fs = append(fs, f)
		}
	}
	if len(fs) == 0 {
		return Session{}, false, false
	}
	refresh(fs, files)
	s, ok = assemble(fs, pricer())
	return s, ok, true
}
