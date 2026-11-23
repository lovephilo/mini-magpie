package agent

import (
	"encoding/json"
	"reflect"
	"slices"
	"sync"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Most agents can't ask the gateway which models it has: magpie writes the
// catalog into a file of the agent's own (Pi's models.json, OpenCode's
// provider block, Codex's model catalog …) when a model is picked through
// magpie. That list was the catalog as it was then, so a provider added
// later never reached the agent, and one removed stayed listed. SyncCatalog
// rewrites each such list whenever the catalog may have changed.

var syncing struct {
	sync.Mutex
	running, again bool
}

// SyncCatalog brings every model list magpie wrote into an agent's files up
// to the catalog as it is now. It is what catalog.Changed is set to, so a
// provider saved or removed, or a vendor's list fetched anew, reaches the
// agents; one already running asks for another round rather than waiting.
// Errors are left for the picker: a file magpie can't write now is one the
// next change, or a pick, writes.
func SyncCatalog() {
	syncing.Lock()
	if syncing.running {
		syncing.again = true
		syncing.Unlock()
		return
	}
	syncing.running = true
	syncing.Unlock()
	for {
		// the catalog built once for every agent's lists, not for each
		// look-up of each (thousands at magpie's start, with 30 providers)
		release := provider.Hold()
		// and each agent's files looked at once a round, not each time
		// one is asked about (#1665: settings.json hundreds of times a
		// round); a write is made from what is on the disk (edit.Read)
		unhold := filememo.Hold()
		renaming := setToFoundGroups()
		for _, a := range All() {
			// a provider named magpie written by hand is the user's, its
			// model list too (handWired)
			if a.Sync != nil && !a.handWired() && (!a.ListOnly || a.Wired()) {
				_ = synced(a.Sync)
			}
			// a field magpie set to a found group's id before (autoref.go)
			if renaming[a.ID] {
				a.renameFoundGroups()
			}
		}
		unhold()
		release()
		syncing.Lock()
		if !syncing.again {
			syncing.running = false
			syncing.Unlock()
			return
		}
		syncing.again = false
		syncing.Unlock()
	}
}

// soon counts the SyncCatalogSoon rounds not done yet. Not a WaitGroup:
// a save may start one while a command's end waits for them.
var soon struct {
	sync.Mutex
	n    int
	idle *sync.Cond
}

func init() { soon.idle = sync.NewCond(&soon.Mutex) }

// SyncCatalogSoon is SyncCatalog behind the caller, which is what
// catalog.Changed is set to: a group or a provider saved answers at once,
// and the agents' files follow a moment later. The sync builds every
// agent's lists and writes the ones that differ. On Windows a file another
// program holds open refuses the rename over it, and steady.Rename waits
// half a second on each such file before giving up; in WSL each file is
// read and written through wsl.exe and \\wsl.localhost. A save that waited
// on it took seconds now and then on Windows, while an agent was at work
// (CyberCaius on Discord: 路由组和供应商编辑保存有时候保存会卡很久). A sync
// already running takes the change in its next round, as SyncCatalog does.
func SyncCatalogSoon() {
	soon.Lock()
	soon.n++
	soon.Unlock()
	go func() {
		defer func() {
			soon.Lock()
			if soon.n--; soon.n == 0 {
				soon.idle.Broadcast()
			}
			soon.Unlock()
		}()
		SyncCatalog()
	}()
}

// SyncCatalogSettled waits for every SyncCatalogSoon round started so far:
// a command that saved something ends with the agents' files written.
func SyncCatalogSettled() {
	soon.Lock()
	for soon.n > 0 {
		soon.idle.Wait()
	}
	soon.Unlock()
}

// syncJSON rewrites the value at key of a JSON file, if the file has one
// there and it differs: an agent that watches its files isn't told of a
// change that isn't one.
func syncJSON(path, key string, value func() any) error {
	cur, ok := edit.GetJSON(path, key)
	if !ok {
		return nil
	}
	v := value()
	if sameJSON(cur, v) {
		return nil
	}
	return edit.SetJSON(path, edit.KV{Path: key, Value: v})
}

// theirsKept is value, magpie's provider block for the agent, with what
// else the block at key of the JSON file holds kept: a key magpie doesn't
// write there, at any depth, is the user's or another tool's (Pi's
// providers.magpie.compat.sendSessionAffinityHeaders, which
// pi-cache-optimizer adds, #1103) and stays. The keys named in whole (the
// model list) are magpie's alone, so a model gone from the catalog leaves
// the agent's list.
func theirsKept(path, key string, value func() any, whole ...string) func() any {
	return func() any {
		v := value()
		cur, ok := edit.GetJSON(path, key)
		if !ok {
			return v
		}
		var have, want map[string]json.RawMessage
		b, err := json.Marshal(v)
		if err != nil || json.Unmarshal([]byte(cur), &have) != nil || have == nil || json.Unmarshal(b, &want) != nil || want == nil {
			return v
		}
		return mergeTheirs(have, want, whole)
	}
}

// mergeTheirs is want with each key of have that want lacks, objects in
// both merged alike; a key named in whole is want's as it is.
func mergeTheirs(have, want map[string]json.RawMessage, whole []string) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(have)+len(want))
	for k, w := range want {
		out[k] = w
	}
	for k, h := range have {
		w, ok := want[k]
		if !ok {
			out[k] = h
			continue
		}
		if slices.Contains(whole, k) {
			continue
		}
		var hm, wm map[string]json.RawMessage
		if json.Unmarshal(h, &hm) != nil || hm == nil || json.Unmarshal(w, &wm) != nil || wm == nil {
			continue
		}
		if b, err := json.Marshal(mergeTheirs(hm, wm, nil)); err == nil {
			out[k] = b
		}
	}
	return out
}

// sameJSON reports whether raw JSON says what v marshals to.
func sameJSON(raw string, v any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	var x, y any
	if json.Unmarshal([]byte(raw), &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}
