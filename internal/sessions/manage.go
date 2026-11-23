package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Native Pi sessions can be moved into Magpie's session trash and restored.

// Managed is a session as the management page lists it: what List has, and
// how big its files are, how many messages it has, and whether it can be
// deleted.
type Managed struct {
	Session
	Size      int64 `json:"size"`
	Messages  int   `json:"messages"`
	Files     int   `json:"files"`
	Deletable bool  `json:"deletable"`
	// Pending: a file of it is still being read for the first time, and
	// what it spent and its messages aren't counted yet (the Sessions page
	// answers before such a read, manage_quick.go)
	Pending bool `json:"pending,omitempty"`
}

// AgentCount is an agent with sessions on this computer, and how many.
type AgentCount struct {
	Agent     string `json:"agent"`
	Count     int    `json:"count"`
	Deletable bool   `json:"deletable"`
}

// Deletable says whether magpie can move an agent's sessions to its trash:
// those kept as files of their own, in a layout magpie knows whole.
func Deletable(agent string) bool { return agent == "pi" }

// ActiveWindow is how recently a session's file may have been written for
// it to count as in use, and not be deleted.
const ActiveWindow = time.Minute

// ErrActive is a session still being written: its agent may be running it.
var ErrActive = errors.New("the session was written to in the last minute; it may still be running")

// Agents are the agents with sessions on this computer, by how many.
func Agents() []AgentCount {
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	return agentCounts(allFiles())
}

func agentCounts(all []file) []AgentCount {
	n := map[string]map[string]bool{}
	for _, f := range all {
		if n[f.agent] == nil {
			n[f.agent] = map[string]bool{}
		}
		n[f.agent][f.key] = true
	}
	out := []AgentCount{}
	for a, keys := range n {
		out = append(out, AgentCount{Agent: a, Count: len(keys), Deletable: Deletable(a)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Agent < out[j].Agent
	})
	return out
}

// ListAgent is every session of one agent, the most recently active first,
// with no limit; one nothing was said in is listed too, to be cleared away.
func ListAgent(agent string) []Managed {
	alias := provider.UsageAlias()
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	out := listAgent(agent, allFiles())
	aliasManaged(out, alias)
	return out
}

// NativeIDs are the ids of every session the agents named keep themselves,
// by agent: one nothing was said in too, as ListAgent lists it.
func NativeIDs(agents map[string]bool) map[string]map[string]bool {
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	return nativeIDs(agents, allFiles())
}

// ManageView is the session management page, read in one pass over every
// agent's files: the agents with sessions, the ids of the sessions of those
// asked for (as NativeIDs), and the agent shown with its sessions (as
// ListAgent).
type ManageView struct {
	Agents   []AgentCount
	Native   map[string]map[string]bool
	Agent    string
	Sessions []Managed
}

// Manage reads the management page. pick, given the counts and the native
// ids of the agents in native, names the agent to list ("" for none); it
// runs under the sessions lock and must not call back into this package.
// Only native's agents and the one picked are read: a change to another
// agent's sessions waits for a page that shows it (#2776).
func Manage(native map[string]bool, pick func([]AgentCount, map[string]map[string]bool) string) ManageView {
	alias := provider.UsageAlias()
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	all := allFiles()
	v := ManageView{Agents: agentCounts(all), Native: nativeIDsWith(native, all, true)}
	v.Agent = pick(v.Agents, v.Native)
	if v.Agent != "" {
		v.Sessions = listAgentWith(v.Agent, all, true)
		aliasManaged(v.Sessions, alias)
	}
	return v
}

// readFor brings want's parses up to date: all of them, or, quick, as
// quickRead does, with pending the paths still being read.
func readFor(want, all []file, quick bool) (pending map[string]bool, done func()) {
	if !quick {
		refresh(want, all)
		return nil, func() {}
	}
	return quickRead(want, all)
}

func nativeIDs(agents map[string]bool, all []file) map[string]map[string]bool {
	return nativeIDsWith(agents, all, false)
}

func nativeIDsWith(agents map[string]bool, all []file, quick bool) map[string]map[string]bool {
	groups := byKey(all, func(f *file) bool { return agents[f.agent] })
	var want []file
	for _, f := range all {
		if !agents[f.agent] {
			continue
		}
		want = append(want, f)
	}
	_, done := readFor(want, all, quick)
	defer done()
	out := map[string]map[string]bool{}
	for a := range agents {
		out[a] = map[string]bool{}
	}
	for _, fs := range groups {
		id := sessionID(fs)
		if a := fs[0].agent; agents[a] {
			for _, sid := range append([]string{id}, subIDs(fs, id)...) {
				out[a][sid] = true
			}
		}
	}
	return out
}

func listAgent(agent string, all []file) []Managed {
	return listAgentWith(agent, all, false)
}

func listAgentWith(agent string, all []file, quick bool) []Managed {
	groups := byKey(all, func(f *file) bool { return f.agent == agent })
	var mine []file
	for _, f := range all {
		if f.agent == agent {
			mine = append(mine, f)
		}
	}
	pending, done := readFor(mine, all, quick)
	defer done()
	price := pricer()
	out := []Managed{}
	for _, fs := range groups {
		s, _ := assemble(fs, price)
		listed(&s)
		m := Managed{Session: s, Files: len(fs)}
		m.Deletable = Deletable(agent) && !s.ReadOnly
		for _, f := range fs {
			m.Size += f.size
			m.Pending = m.Pending || pending[f.path]
			if st := cache[f.path]; st != nil && f.main {
				for _, d := range st.Days.all() {
					m.Messages += d.Prompts + d.Replies
				}
			}
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Last.Equal(out[j].Last) {
			return out[i].Last.After(out[j].Last)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// listed fills in what assemble leaves out of a session nothing was said
// in, as ListAgent lists it and Find finds it: how to resume it, and
// whether its conversation can be read.
func listed(s *Session) {
	if s.Resume == "" && !s.ReadOnly {
		s.Resume = resumeFor(s.Cwd, s.Path)
	}
	s.Transcript = readable(*s)
}

// TrashDir is where deleted sessions are kept: <magpie dir>/trash/sessions.
func TrashDir() string { return filepath.Join(settings.Dir(), "trash", "sessions") }

// Trashed is a deleted session in magpie's trash.
type Trashed struct {
	Key     string    `json:"key"` // its folder in the trash, <agent>/<name>
	Agent   string    `json:"agent"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Cwd     string    `json:"cwd"`
	Last    time.Time `json:"last"`
	Deleted time.Time `json:"deleted"`
	Size    int64     `json:"size"`
	Items   []moved   `json:"items"`
	// Gateway: a session seen only through magpie's gateway, whose items
	// are the conversation text magpie recorded of it (gateway_delete.go)
	Gateway bool `json:"gateway,omitempty"`
	// GatewayAgents names the original recording identities, when they differ
	// from Agent or there is more than one. Absent on older trash notes.
	GatewayAgents []string `json:"gateway_agents,omitempty"`
	// GatewaySessions are the gateway projections represented by a native
	// session, including its subagents. Their recordings share this entry.
	GatewaySessions []gatewayRecovery `json:"gateway_sessions,omitempty"`
	// Forgot: a session of an agent that is gone, taken off the list
	// (Forget); nothing of it was moved, Restore lists it again
	Forgot bool `json:"forgot,omitempty"`
}

// GatewayDeletion describes one projected session represented by a native
// session. Agents are the original recording identities, before client mapping.
type GatewayDeletion struct {
	ID     string    `json:"id"`
	Last   time.Time `json:"last"`
	Agents []string  `json:"agents"`
}

type gatewayRecovery struct {
	GatewayDeletion
	Items []moved `json:"items"`
}

// moved is one file or folder of a session moved to the trash: where it
// was, and its name in the trash folder's files/.
type moved struct {
	From string `json:"from"`
	Name string `json:"name"`
}

// manifest is the note kept beside a trashed session's files.
const manifest = "session.json"

// Delete moves a Pi session and its subagent files into the trash.
// A session that may still be active returns ErrActive.
func Delete(agent, id string) (Trashed, error) {
	return DeleteWithGateway(agent, id, nil)
}

// DeleteWithGateway moves a Pi session and the supplied gateway projections
// matching its own and its subagents' identities into one recovery entry.
func DeleteWithGateway(agent, id string, gateway map[string]GatewayDeletion) (Trashed, error) {
	if !Deletable(agent) {
		return Trashed{}, fmt.Errorf("magpie can't delete %s sessions", agent)
	}
	if !safeID.MatchString(id) {
		return Trashed{}, errors.New("no such session")
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	all := allFiles()
	groups := byKey(all, func(f *file) bool { return f.agent == agent })
	var mine []file
	for _, f := range all {
		if f.agent == agent {
			mine = append(mine, f)
		}
	}
	refresh(mine, all)
	var fs []file
	var s Session
	price := pricer()
	for _, g := range groups {
		if one, _ := assembleListed(g, price); one.ID == id {
			fs, s = g, one
			break
		}
	}
	if len(fs) == 0 {
		return Trashed{}, errors.New("no such session")
	}
	if s.ReadOnly {
		return Trashed{}, errors.New("this session is read only")
	}
	paths := sessionPaths(fs)
	if len(paths) == 0 {
		return Trashed{}, errors.New("no such session")
	}
	for i, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return Trashed{}, fmt.Errorf("resolve session path %s: %w", path, err)
		}
		paths[i] = abs
	}
	now := time.Now()
	for _, p := range paths {
		if recent(p, now) {
			return Trashed{}, ErrActive
		}
	}
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	gatewayGroups, err := nativeGatewayRecovery(s, gateway, now)
	if err != nil {
		return Trashed{}, err
	}
	t := Trashed{Agent: agent, ID: id, Title: s.Title, Cwd: s.Cwd, Last: s.Last, Deleted: now, GatewaySessions: gatewayGroups}
	for i, p := range paths {
		t.Items = append(t.Items, moved{From: p, Name: strconv.Itoa(i) + "-" + filepath.Base(p)})
		t.Size += sizeOf(p)
	}
	items := append([]moved(nil), t.Items...)
	for _, group := range gatewayGroups {
		for _, item := range group.Items {
			size, err := gatewayBucketSize(item.From)
			if err != nil {
				return Trashed{}, err
			}
			t.Size += size
			items = append(items, item)
		}
	}
	name := now.UTC().Format("20060102T150405.000000000") + "-" + id
	dir := filepath.Join(TrashDir(), agent, name)
	t.Key = agent + "/" + name
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return Trashed{}, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Trashed{}, err
	}
	if err := os.Mkdir(filepath.Join(dir, "files"), 0o700); err != nil {
		return Trashed{}, errors.Join(err, os.RemoveAll(dir))
	}
	// A complete note precedes every move, including when a move fails.
	if err := writeManifest(dir, t); err != nil {
		return Trashed{}, errors.Join(err, os.RemoveAll(dir))
	}
	rollback := func(cause error, done []moved) (Trashed, error) {
		if err := rollbackGatewayMoves(dir, done, false); err != nil {
			return Trashed{}, errors.Join(cause, fmt.Errorf("rollback incomplete; recovery data kept in %s: %w", dir, err))
		}
		var partial *gatewayMoveIncomplete
		if errors.As(cause, &partial) {
			return Trashed{}, fmt.Errorf("recovery data kept in %s: %w", dir, cause)
		}
		return Trashed{}, errors.Join(cause, os.RemoveAll(dir))
	}
	for i, item := range items {
		if err := moveGateway(item.From, filepath.Join(dir, "files", item.Name)); err != nil {
			return rollback(err, items[:i])
		}
	}
	if err := hideNativeGateway(t); err != nil {
		return rollback(err, items)
	}
	for _, f := range fs {
		delete(cache, f.path)
	}
	saveCache()
	return t, nil
}

// sessionPaths are the files and folders a session's delete moves, none
// inside another.
func sessionPaths(fs []file) []string {
	var paths []string
	for _, f := range fs {
		if _, err := os.Lstat(f.path); err == nil {
			paths = append(paths, f.path)
		}
	}
	return paths
}

func recent(p string, now time.Time) bool {
	hot := false
	filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if fi, err := d.Info(); err == nil && now.Sub(fi.ModTime()) < ActiveWindow {
			hot = true
			return filepath.SkipAll
		}
		return nil
	})
	return hot
}

func sizeOf(p string) int64 {
	var n int64
	filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func writeManifest(dir string, t Trashed) error {
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, manifest+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, manifest))
}

// move renames a file or folder, or copies it and then removes it when the
// two are on different volumes.
func move(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s is already there", to)
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	} else if !errors.Is(err, crossDeviceErr) {
		return err
	}
	if err := copyAll(from, to); err != nil {
		os.RemoveAll(to)
		return err
	}
	return os.RemoveAll(from)
}

func copyAll(from, to string) error {
	return filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(dst, fi.Mode().Perm()|0o700)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return copySymlink(target, dst, fi)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			os.Chtimes(dst, fi.ModTime(), fi.ModTime())
		}
		return err
	})
}

// Trash is what is in magpie's session trash, the latest deleted first.
func Trash() []Trashed {
	out := []Trashed{}
	notes, _ := filepath.Glob(filepath.Join(TrashDir(), "*", "*", manifest))
	for _, p := range notes {
		var t Trashed
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &t) != nil {
			continue
		}
		// gateway mode lists what the gateway kept, not this computer's
		// agents' sessions (OwnOff)
		if !t.Gateway && ownOff() {
			continue
		}
		dir := filepath.Dir(p)
		t.Key = filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		if t.Gateway || len(t.GatewaySessions) > 0 {
			// Gateway text can expire or be cleared while it waits here.
			t.Size = sizeOf(filepath.Join(dir, "files"))
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Deleted.After(out[j].Deleted) })
	return out
}

// trashFolder is a trash key's folder, or "" for a key that isn't one.
func trashFolder(key string) string {
	agent, name, ok := strings.Cut(key, "/")
	if !ok || !safeID.MatchString(agent) || name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return ""
	}
	return filepath.Join(TrashDir(), agent, name)
}

// Purge erases a trashed session for good: its folder in magpie's trash,
// files and note. Only when the reader asks for it (#487); nothing is ever
// erased by itself. A key that isn't a trashed session's, or whose folder
// (or its agent's) is a link that could lead out of the trash, is refused.
func Purge(key string) error {
	dir := trashFolder(key)
	if dir == "" {
		return errors.New("no such deleted session")
	}
	if !isGatewayKey(key) && ownOff() {
		return ErrNotRead
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{filepath.Dir(dir), dir} {
		if fi, err := os.Lstat(p); err != nil || !fi.IsDir() {
			return errors.New("no such deleted session")
		}
	}
	if fi, err := os.Lstat(filepath.Join(dir, manifest)); err != nil || !fi.Mode().IsRegular() {
		return errors.New("no such deleted session")
	}
	return os.RemoveAll(dir)
}

// Restore moves a trashed session's files back where they were. Nothing is
// moved when any of those places is taken again.
func Restore(key string) (Trashed, error) {
	dir := trashFolder(key)
	if dir == "" {
		return Trashed{}, errors.New("no such deleted session")
	}
	var t Trashed
	b, err := os.ReadFile(filepath.Join(dir, manifest))
	if err != nil || json.Unmarshal(b, &t) != nil {
		return Trashed{}, errors.New("no such deleted session")
	}
	t.Key = key
	if !isGatewayKey(key) && ownOff() {
		return Trashed{}, ErrNotRead
	}
	mu.Lock()
	defer mu.Unlock()
	if err := validateRecoveryData(dir, b, t); err != nil {
		return Trashed{}, err
	}
	if isGatewayKey(key) {
		if err := validateGatewayRecovery(t); err != nil {
			return Trashed{}, err
		}
		if err := restoreGateway(dir, t); err != nil {
			return Trashed{}, err
		}
		if err := os.RemoveAll(dir); err != nil {
			return Trashed{}, err
		}
		return t, nil
	}
	for _, m := range t.Items {
		if !filepath.IsAbs(m.From) {
			return Trashed{}, errors.New("restore requires an absolute destination path on this computer")
		}
		if _, err := os.Lstat(m.From); err == nil {
			return Trashed{}, fmt.Errorf("%s is there again; nothing was restored", m.From)
		} else if !errors.Is(err, os.ErrNotExist) {
			return Trashed{}, err
		}
		if m.Name != filepath.Base(m.Name) || m.Name == "" {
			return Trashed{}, errors.New("the trash note is damaged")
		}
	}
	if len(t.GatewaySessions) > 0 {
		if err := restoreNativeGateway(dir, t); err != nil {
			return Trashed{}, err
		}
		if err := os.RemoveAll(dir); err != nil {
			return Trashed{}, err
		}
		return t, nil
	}
	for i, m := range t.Items {
		if err := move(filepath.Join(dir, "files", m.Name), m.From); err != nil {
			// those put back go to the trash again, so it stays whole
			for _, back := range t.Items[:i] {
				move(back.From, filepath.Join(dir, "files", back.Name))
			}
			return Trashed{}, err
		}
	}
	os.RemoveAll(dir)
	return t, nil
}

// validateRecoveryData refuses to discard fields or files a restore cannot
// account for, including a file moved before its manifest was updated.
func validateRecoveryData(dir string, b []byte, t Trashed) error {
	additional := errors.New("this deleted session contains additional recovery data; use a compatible magpie version or recover the files manually")
	var known Trashed
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&known); err != nil {
		return additional
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read deleted session: %w", err)
	}
	for _, entry := range entries {
		switch entry.Name() {
		case manifest:
			if !entry.Type().IsRegular() {
				return additional
			}
		case "files":
			if !entry.IsDir() {
				return additional
			}
		default:
			return additional
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "files"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read deleted session files: %w", err)
	}
	expected := make(map[string]bool, len(t.Items))
	for _, m := range t.Items {
		expected[m.Name] = true
	}
	for _, group := range t.GatewaySessions {
		for _, m := range group.Items {
			expected[m.Name] = true
		}
	}
	for _, file := range files {
		if !expected[file.Name()] {
			return additional
		}
	}
	return nil
}
