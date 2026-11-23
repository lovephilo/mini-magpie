package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/lastgood"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Deleting a gateway session (lc on Discord: a Claude Code session seen only
// through magpie's gateway was listed "read only"). Such a session has no
// file of the agent's on this computer, so what magpie can delete is what it
// keeps of it: its row in the session lists, and the conversation text it
// recorded, if any. The text is moved into magpie's trash like a native
// session's files, under trash/sessions/gateway/, and the row is hidden up
// to the last request it had; Restore moves the text back and shows the row
// again. The usage ledger is never touched, so Usage's totals stay as they
// were, and a request under the same session after the delete lists it
// again. Trashed text still expires with the recording's 7 days, and
// clearing the recorded conversations clears it too: the recording promises
// that much.

// gatewayTrash is the trash folder (and key prefix) of deleted gateway
// sessions; no agent has this id.
const gatewayTrash = "gateway"

var hiddenMu sync.Mutex

func gatewayHiddenPath() string { return filepath.Join(settings.Dir(), "gateway-sessions-hidden.json") }

type hiddenGateway struct {
	Agent    string    `json:"agent"`
	ID       string    `json:"id"`
	Last     time.Time `json:"last"`
	Deletion string    `json:"deletion,omitempty"`
}

func readHidden() []hiddenGateway {
	var out []hiddenGateway
	b, err := os.ReadFile(gatewayHiddenPath())
	if err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

func writeHidden(list []hiddenGateway) error {
	if err := keepUnreadHidden(); err != nil {
		return err
	}
	if len(list) == 0 {
		if err := os.Remove(gatewayHiddenPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	tmp := gatewayHiddenPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, gatewayHiddenPath())
}

// keepUnreadHidden copies a gateway-sessions-hidden.json that doesn't parse
// aside before it is written over (or taken away): it holds the deletions
// magpie made before, and a read that came back empty is unknown, not
// nothing. A copy that can't be made stops the write.
func keepUnreadHidden() error {
	return lastgood.KeepUnparsed(gatewayHiddenPath(), lastgood.Into[[]hiddenGateway])
}

// GatewayVisibility holds one snapshot of source and legacy display markers.
type GatewayVisibility struct {
	Deleted func(agent, id string) (time.Time, bool)
	Legacy  func(agent, id string) (time.Time, bool)
}

// GatewayVisibilityNow reads the deletion markers once. Older markers had no
// deletion key and could name only the displayed identity.
func GatewayVisibilityNow() GatewayVisibility {
	hiddenMu.Lock()
	list := readHidden()
	hiddenMu.Unlock()
	all, legacy := map[[2]string]time.Time{}, map[[2]string]time.Time{}
	for _, h := range list {
		key := [2]string{h.Agent, h.ID}
		if at, ok := all[key]; !ok || h.Last.After(at) {
			all[key] = h.Last
		}
		if h.Deletion == "" {
			if at, ok := legacy[key]; !ok || h.Last.After(at) {
				legacy[key] = h.Last
			}
		}
	}
	check := func(m map[[2]string]time.Time) func(string, string) (time.Time, bool) {
		return func(agent, id string) (time.Time, bool) {
			at, ok := m[[2]string{agent, id}]
			return at, ok
		}
	}
	return GatewayVisibility{Deleted: check(all), Legacy: check(legacy)}
}

// GatewayHidden says whether a gateway session was deleted: true when it
// was, and had no request after its last one then.
func GatewayHidden() func(agent, id string, last time.Time) bool {
	visibility := GatewayVisibilityNow()
	return func(agent, id string, last time.Time) bool {
		at, ok := visibility.Deleted(agent, id)
		return ok && !last.After(at)
	}
}

// GatewaySizes is what conversation text magpie keeps of each gateway
// session, in bytes, read in one walk of the store.
func GatewaySizes() func(agent, id string) int64 {
	by := map[string]int64{}
	gatewayMu.Lock()
	root := gatewayDir()
	gatewayMu.Unlock()
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			by[filepath.Base(filepath.Dir(p))] += fi.Size()
		}
		return nil
	})
	return func(agent, id string) int64 { return by[gatewayIdentity(agent, id)] }
}

// DeleteGateway deletes a gateway session recorded under one agent.
func DeleteGateway(agent, id string, title string, last time.Time) (Trashed, error) {
	return DeleteGatewayOf(agent, id, title, last, []string{agent})
}

// DeleteGatewayOf moves all named recording identities into one trash entry.
// Agent is the displayed identity whose hidden marker is managed by the entry.
func DeleteGatewayOf(agent, id, title string, last time.Time, agents []string) (Trashed, error) {
	agents = gatewayAgents(agents)
	if agent == "" || id == "" || len(agents) == 0 {
		return Trashed{}, errors.New("no such session")
	}
	now := time.Now()
	if now.Sub(last) < ActiveWindow {
		return Trashed{}, ErrActive
	}
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	items, err := gatewayBuckets(agents, id)
	if err != nil {
		return Trashed{}, err
	}
	t := Trashed{Agent: agent, ID: id, Title: title, Last: last, Deleted: now, Gateway: true, Items: items}
	if len(agents) != 1 || agents[0] != agent {
		t.GatewayAgents = agents
	}
	for _, m := range t.Items {
		size, err := gatewayBucketSize(m.From)
		if err != nil {
			return Trashed{}, err
		}
		t.Size += size
	}
	name := now.UTC().Format("20060102T150405.000000000") + "-" + gatewayIdentity(agent, id)[:16]
	dir := filepath.Join(TrashDir(), gatewayTrash, name)
	t.Key = gatewayTrash + "/" + name
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return Trashed{}, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Trashed{}, err
	}
	if err := os.Mkdir(filepath.Join(dir, "files"), 0o700); err != nil {
		return Trashed{}, errors.Join(err, os.RemoveAll(dir))
	}
	// The complete note precedes every move, so an interrupted delete retains
	// the destination of each file already moved into the trash.
	if err := writeManifest(dir, t); err != nil {
		return Trashed{}, errors.Join(err, os.RemoveAll(dir))
	}
	rollback := func(cause error, moved []moved) (Trashed, error) {
		if err := rollbackGatewayMoves(dir, moved, false); err != nil {
			return Trashed{}, errors.Join(cause, fmt.Errorf("rollback incomplete; recovery data kept in %s: %w", dir, err))
		}
		var partial *gatewayMoveIncomplete
		if errors.As(cause, &partial) {
			return Trashed{}, fmt.Errorf("recovery data kept in %s: %w", dir, cause)
		}
		return Trashed{}, errors.Join(cause, os.RemoveAll(dir))
	}
	for i, m := range t.Items {
		if err := moveGateway(m.From, filepath.Join(dir, "files", m.Name)); err != nil {
			return rollback(err, t.Items[:i])
		}
	}
	hiddenMu.Lock()
	defer hiddenMu.Unlock()
	list := readHidden()
	for _, source := range gatewayAgents(append([]string{agent}, agents...)) {
		list = append(list, hiddenGateway{Agent: source, ID: id, Last: last, Deletion: t.Key})
	}
	if err := writeHidden(list); err != nil {
		return rollback(err, t.Items)
	}
	return t, nil
}

// nativeGatewayRecovery prepares the projections actually represented by s.
// Called under gatewayMu, before any native or recorded file is moved.
func nativeGatewayRecovery(s Session, projections map[string]GatewayDeletion, now time.Time) ([]gatewayRecovery, error) {
	var groups []gatewayRecovery
	seen := map[string]bool{}
	for _, key := range GatewayKeys(s) {
		_, id, ok := strings.Cut(key, "|")
		projection, found := projections[id]
		if !ok || !found || seen[id] {
			continue
		}
		seen[id] = true
		projection.Agents = gatewayAgents(projection.Agents)
		if projection.ID != id || len(projection.Agents) == 0 {
			return nil, errors.New("invalid gateway session identity")
		}
		if now.Sub(projection.Last) < ActiveWindow {
			return nil, ErrActive
		}
		items, err := gatewayBuckets(projection.Agents, id)
		if err != nil {
			return nil, err
		}
		for i := range items {
			day := filepath.Base(filepath.Dir(items[i].From))
			items[i].Name = day + "-" + filepath.Base(items[i].From)
		}
		groups = append(groups, gatewayRecovery{GatewayDeletion: projection, Items: items})
	}
	return groups, nil
}

func hideNativeGateway(t Trashed) error {
	if len(t.GatewaySessions) == 0 {
		return nil
	}
	hiddenMu.Lock()
	defer hiddenMu.Unlock()
	list := readHidden()
	for _, group := range t.GatewaySessions {
		for _, source := range gatewayAgents(append([]string{t.Agent}, group.Agents...)) {
			list = append(list, hiddenGateway{Agent: source, ID: group.ID, Last: group.Last, Deletion: t.Key})
		}
	}
	return writeHidden(list)
}

// validateNativeGatewayRecovery binds the recorded folders to the original
// source identities and ensures no two items share a trash name.
func validateNativeGatewayRecovery(t Trashed) error {
	bad := errors.New("the trash note is damaged")
	if t.Gateway || t.Agent != "pi" {
		return bad
	}
	names, destinations, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, item := range t.Items {
		if item.Name == "" || item.Name != filepath.Base(item.Name) || names[item.Name] || destinations[item.From] {
			return bad
		}
		names[item.Name], destinations[item.From] = true, true
	}
	for _, group := range t.GatewaySessions {
		if group.ID == "" || len(group.Agents) == 0 || ids[group.ID] {
			return bad
		}
		ids[group.ID] = true
		note := Trashed{Gateway: true, Agent: t.Agent, ID: group.ID, GatewayAgents: group.Agents, Items: group.Items}
		if err := validateGatewayRecovery(note); err != nil {
			return err
		}
		for _, item := range group.Items {
			if names[item.Name] || destinations[item.From] {
				return bad
			}
			names[item.Name], destinations[item.From] = true, true
		}
	}
	return nil
}

// restoreNativeGateway restores native files and recorded sources together.
// Missing gateway items were cleared or expired while in the trash.
func restoreNativeGateway(dir string, t Trashed) error {
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	if err := validateNativeGatewayRecovery(t); err != nil {
		return err
	}
	back := append([]moved(nil), t.Items...)
	for _, group := range t.GatewaySessions {
		for _, item := range group.Items {
			info, err := os.Lstat(filepath.Join(dir, "files", item.Name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return errors.New("the trash note is damaged")
			}
			if _, err := os.Lstat(item.From); err == nil {
				return errors.New("the session was recorded again that day; nothing was restored")
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			back = append(back, item)
		}
	}
	rollback := func(cause error, done []moved) error {
		if err := rollbackGatewayMoves(dir, done, true); err != nil {
			return errors.Join(cause, fmt.Errorf("rollback incomplete; recovery data kept in %s: %w", dir, err))
		}
		return cause
	}
	for i, item := range back {
		if err := moveGateway(filepath.Join(dir, "files", item.Name), item.From); err != nil {
			return rollback(err, back[:i])
		}
	}
	hiddenMu.Lock()
	defer hiddenMu.Unlock()
	list := readHidden()
	kept := list[:0]
	for _, h := range list {
		if h.Deletion != t.Key {
			kept = append(kept, h)
		}
	}
	if err := writeHidden(kept); err != nil {
		return rollback(err, back)
	}
	return nil
}

// gatewayBuckets finds each source without a glob, so an unreadable store is
// an error rather than an apparently empty session.
func gatewayBuckets(agents []string, id string) ([]moved, error) {
	items := []moved{}
	days, err := os.ReadDir(gatewayDir())
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, day := range days {
		if !day.IsDir() && day.Type()&os.ModeSymlink == 0 {
			continue
		}
		for _, agent := range agents {
			hash := gatewayIdentity(agent, id)
			path := filepath.Join(gatewayDir(), day.Name(), hash)
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if _, err := time.Parse(time.DateOnly, day.Name()); err != nil || !info.IsDir() {
				return nil, fmt.Errorf("invalid gateway recording folder %s", path)
			}
			name := day.Name()
			if len(agents) > 1 {
				name += "-" + hash
			}
			items = append(items, moved{From: path, Name: name})
		}
	}
	return items, nil
}

func gatewayBucketSize(path string) (int64, error) {
	var size int64
	err := filepath.WalkDir(path, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	return size, err
}

// gatewayMoveIncomplete means a failed move left a destination behind. Its
// trash note must be kept: a cross-volume copy can succeed before the source
// fails to be removed.
type gatewayMoveIncomplete struct{ error }

func (e *gatewayMoveIncomplete) Unwrap() error { return e.error }

// moveGateway supports the same cross-volume moves as other sessions and
// reports any destination left by a failed move for manual recovery.
func moveGateway(from, to string) error {
	if err := move(from, to); err != nil {
		if _, statErr := os.Lstat(to); statErr == nil || !errors.Is(statErr, os.ErrNotExist) {
			return &gatewayMoveIncomplete{err}
		}
		return err
	}
	return nil
}

// validateGatewayRecovery accepts legacy date-only names and the newer
// date-and-identity names, and binds every destination to a recorded source.
func validateGatewayRecovery(t Trashed) error {
	bad := errors.New("the trash note is damaged")
	if !t.Gateway || t.Agent == "" || t.ID == "" {
		return bad
	}
	agents := t.GatewayAgents
	if agents == nil {
		agents = []string{t.Agent}
	}
	if len(agents) == 0 || len(gatewayAgents(agents)) != len(agents) {
		return bad
	}
	hashes := make(map[string]bool, len(agents))
	for _, agent := range agents {
		hashes[gatewayIdentity(agent, t.ID)] = true
	}
	names, destinations := map[string]bool{}, map[string]bool{}
	for _, m := range t.Items {
		day := filepath.Base(filepath.Dir(m.From))
		hash := filepath.Base(m.From)
		if _, err := time.Parse(time.DateOnly, day); err != nil || !hashes[hash] ||
			m.From != filepath.Join(gatewayDir(), day, hash) || names[m.Name] || destinations[m.From] {
			return bad
		}
		if len(agents) == 1 {
			if m.Name != day && m.Name != day+"-"+hash {
				return bad
			}
		} else if m.Name != day+"-"+hash {
			return bad
		}
		names[m.Name], destinations[m.From] = true, true
	}
	return nil
}

// rollbackGatewayMoves reverses completed moves, leaving their note in place
// if any reversal fails. toTrash reverses a partially completed restore.
func rollbackGatewayMoves(dir string, items []moved, toTrash bool) error {
	var errs []error
	for i := len(items) - 1; i >= 0; i-- {
		m := items[i]
		from, to := filepath.Join(dir, "files", m.Name), m.From
		if toTrash {
			from, to = to, from
		}
		if err := moveGateway(from, to); err != nil {
			errs = append(errs, fmt.Errorf("restore %s to %s: %w", from, to, err))
		}
	}
	return errors.Join(errs...)
}

// restoreGateway moves unexpired text back and removes this deletion's hidden
// marker. Any failed step rolls completed moves back into the trash.
func restoreGateway(dir string, t Trashed) error {
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	var back []moved
	for _, m := range t.Items {
		info, err := os.Lstat(filepath.Join(dir, "files", m.Name))
		if errors.Is(err, os.ErrNotExist) {
			continue // expired or cleared
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("the trash note is damaged")
		}
		if _, err := os.Lstat(m.From); err == nil {
			return errors.New("the session was recorded again that day; nothing was restored")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		back = append(back, m)
	}
	rollback := func(cause error, done []moved) error {
		if err := rollbackGatewayMoves(dir, done, true); err != nil {
			return errors.Join(cause, fmt.Errorf("rollback incomplete; recovery data kept in %s: %w", dir, err))
		}
		return cause
	}
	for i, m := range back {
		if err := moveGateway(filepath.Join(dir, "files", m.Name), m.From); err != nil {
			return rollback(err, back[:i])
		}
	}
	hiddenMu.Lock()
	defer hiddenMu.Unlock()
	list := readHidden()
	ownMarker := false
	for _, h := range list {
		if h.ID == t.ID && h.Deletion == t.Key {
			ownMarker = true
			break
		}
	}
	kept := list[:0]
	for _, h := range list {
		if h.ID == t.ID && h.Deletion == t.Key {
			continue
		}
		// Older deletions did not record their trash key.
		if !ownMarker && h.Deletion == "" && h.Agent == t.Agent && h.ID == t.ID && h.Last.Equal(t.Last) {
			continue
		}
		kept = append(kept, h)
	}
	if err := writeHidden(kept); err != nil {
		return rollback(err, back)
	}
	return nil
}

// nativeGatewayTrash reads only Pi trash entries that include gateway text.
// Unknown or damaged recovery data is never used to erase a file.
type nativeGatewayTrashEntry struct {
	dir string
	t   Trashed
}

func nativeGatewayTrash() ([]nativeGatewayTrashEntry, error) {
	root := filepath.Join(TrashDir(), "pi")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []nativeGatewayTrashEntry
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		b, err := os.ReadFile(filepath.Join(dir, manifest))
		if err != nil {
			return nil, fmt.Errorf("read Pi trash %s: %w", dir, err)
		}
		var t Trashed
		if err := json.Unmarshal(b, &t); err != nil {
			return nil, fmt.Errorf("read Pi trash %s: %w", dir, err)
		}
		if len(t.GatewaySessions) == 0 {
			continue
		}
		if err := validateRecoveryData(dir, b, t); err != nil {
			return nil, fmt.Errorf("read Pi trash %s: %w", dir, err)
		}
		if err := validateNativeGatewayRecovery(t); err != nil {
			return nil, fmt.Errorf("read Pi trash %s: %w", dir, err)
		}
		result = append(result, nativeGatewayTrashEntry{dir: dir, t: t})
	}
	return result, nil
}

func nativeGatewayTrashFiles() ([]string, error) {
	entries, err := nativeGatewayTrash()
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		for _, group := range entry.t.GatewaySessions {
			for _, item := range group.Items {
				path := filepath.Join(entry.dir, "files", item.Name)
				if _, err := os.Lstat(path); err == nil {
					paths = append(paths, path)
				} else if !errors.Is(err, os.ErrNotExist) {
					return nil, err
				}
			}
		}
	}
	return paths, nil
}

func clearNativeGatewayTrash(expired func(date string) bool) error {
	entries, err := nativeGatewayTrash()
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		for _, group := range entry.t.GatewaySessions {
			for _, item := range group.Items {
				date := filepath.Base(filepath.Dir(item.From))
				if expired == nil || expired(date) {
					if err := os.RemoveAll(filepath.Join(entry.dir, "files", item.Name)); err != nil {
						errs = append(errs, err)
					}
				}
			}
		}
	}
	return errors.Join(errs...)
}

// gatewayTrashFiles lists all files in gateway trash, including unknown ones,
// so HasGatewayConversations remains conservative when data cannot be read.
func gatewayTrashFiles() ([]string, error) {
	root := filepath.Join(TrashDir(), gatewayTrash)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nativeGatewayTrashFiles()
	}
	if err != nil {
		return nil, err
	}
	paths, err := nativeGatewayTrashFiles()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			paths = append(paths, filepath.Join(root, entry.Name()))
			continue
		}
		entryDir := filepath.Join(root, entry.Name())
		contents, err := os.ReadDir(entryDir)
		if err != nil {
			return nil, err
		}
		for _, item := range contents {
			if item.Name() == manifest {
				continue
			}
			if item.Name() != "files" || !item.IsDir() {
				paths = append(paths, filepath.Join(entryDir, item.Name()))
				continue
			}
			dir := filepath.Join(entryDir, "files")
			files, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			for _, file := range files {
				paths = append(paths, filepath.Join(dir, file.Name()))
			}
		}
	}
	return paths, nil
}

// clearGatewayTrash erases only text named in understood gateway notes. Other
// recovery data stays in the trash. Called under gatewayMu.
func clearGatewayTrash(expired func(date string) bool) error {
	root := filepath.Join(TrashDir(), gatewayTrash)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return clearNativeGatewayTrash(expired)
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() {
			errs = append(errs, fmt.Errorf("gateway trash contains additional recovery data: %s", filepath.Join(root, entry.Name())))
			continue
		}
		dir := filepath.Join(root, entry.Name())
		b, err := os.ReadFile(filepath.Join(dir, manifest))
		if err != nil {
			errs = append(errs, fmt.Errorf("read gateway trash %s: %w", dir, err))
			continue
		}
		var t Trashed
		if err := json.Unmarshal(b, &t); err != nil {
			errs = append(errs, fmt.Errorf("read gateway trash %s: %w", dir, err))
			continue
		}
		if err := validateRecoveryData(dir, b, t); err != nil {
			errs = append(errs, fmt.Errorf("read gateway trash %s: %w", dir, err))
			continue
		}
		if err := validateGatewayRecovery(t); err != nil {
			errs = append(errs, fmt.Errorf("read gateway trash %s: %w", dir, err))
			continue
		}
		files := filepath.Join(dir, "files")
		info, err := os.Lstat(files)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			if err == nil {
				err = errors.New("not a directory")
			}
			errs = append(errs, fmt.Errorf("read gateway trash %s: %w", files, err))
			continue
		}
		for _, m := range t.Items {
			date := filepath.Base(filepath.Dir(m.From))
			if expired == nil || expired(date) {
				if err := os.RemoveAll(filepath.Join(dir, "files", m.Name)); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errors.Join(errs...), clearNativeGatewayTrash(expired))
}

func isGatewayKey(key string) bool { return strings.HasPrefix(key, gatewayTrash+"/") }
