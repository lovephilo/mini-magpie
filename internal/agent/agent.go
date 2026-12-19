// Package agent describes every coding agent magpie can drive: where its config
// lives, which fields matter (model, effort, …) and which values to offer.
package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/proc"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Option is one value the picker offers for a field.
type Option struct {
	Value string   `json:"value"`
	Label string   `json:"label,omitempty"` // display name, when the value is an id
	Note  string   `json:"note"`
	Icon  string   `json:"icon,omitempty"`  // bundled icon name
	Icons []string `json:"icons,omitempty"` // a routing group's providers' icons, stacked
	Group string   `json:"group,omitempty"` // section header in the picker
	// GroupIcon is the group's own logo in the picker's rail, when it is
	// not the first model's (a provider serving other vendors' models)
	GroupIcon string `json:"groupIcon,omitempty"`
	Ref       string `json:"ref,omitempty"`  // the catalog model, the same in every agent
	Free      bool   `json:"free,omitempty"` // costs its subscription nothing
	// Zero is a model its provider lists at $0 (provider.PricedFree), where
	// Free is the vendor's own word: the picker says free by it too
	// (jiangguochao666 on X)
	Zero bool `json:"zero,omitempty"`
	// Rate and RateWas are the credits a request costs its subscription,
	// as a multiple, and before a discount running now (Qoder's 0.5×,
	// WorkBuddy's x0.03), when its vendor lists them
	Rate    float64 `json:"rate,omitempty"`
	RateWas float64 `json:"rateWas,omitempty"`
	// Context is the tokens the model takes, when known; the picker marks
	// the large ones
	Context int `json:"context,omitempty"`
	// Takes, on an effort field's default (Value ""), is the level the
	// agent takes for the model with none set (Codex: the catalog entry's
	// default_reasoning_level), shown beside "default"
	Takes string `json:"takes,omitempty"`
	// Direct names who the agent asks for this model itself, on its own
	// sign-in or key, with magpie not in the way ("Anthropic"): its config
	// then names no magpie endpoint, which is right, not a failed setup
	Direct string `json:"direct,omitempty"`
	// Via is a model of the agent's own it asks through magpie's gateway,
	// on its own sign-in all the same (Codex's while routed by its base
	// URL): the picker says via magpie by it, as by a catalog model's
	Via bool `json:"via,omitempty"`
	// Same is a model magpie serves on the very account the agent is
	// signed in to itself, so the agent reaches it on its own too: the
	// picker folds these into one row a click opens (Claude Code, #496)
	Same bool `json:"same,omitempty"`
	// Served is a model of the agent's own that magpie's list shows it
	// too, on the very account it is signed in to (Codex's ChatGPT
	// models, its list's Codex section): not left out with the agent's
	// own models (Picks), as the list's tick decides it (shiqi_40904: a
	// routing group switched on took every one out of Codex's picker)
	Served bool `json:"served,omitempty"`
	// Alias is the value of the option a dated id is another name of
	// (claude-opus-4-5-20251101 → claude-opus-4-5): the picker shows one
	// row for the two, the alias, unless the dated one is the value set
	Alias string `json:"alias,omitempty"`
	// FastFor is the agent a catalog model with a fast mode (provider.
	// CanFast) is switched fast or not for, by the model in the picker
	// (#954): the one whose requests the gateway sends it on; Fast is
	// whether it is now (provider.IsFastPick)
	FastFor string `json:"fastFor,omitempty"`
	Fast    bool   `json:"fast,omitempty"`
	// OwnFast: its fast mode is a GPT model's on a provider the user added
	// by its address (provider.OwnFast, #1615), asked for there as OpenAI's
	// priority, which the provider may or may not serve
	OwnFast bool `json:"ownFast,omitempty"`
	// UltraOK: an account offers the model as Ultrafast (provider.CanUltra,
	// #1954), so the fast switch has a third setting; Ultra is whether it
	// is on (provider.IsUltraPick)
	UltraOK bool `json:"ultraOk,omitempty"`
	Ultra   bool `json:"ultra,omitempty"`

	// own: served on the agent's own sign-in (viaMagpie), for Same
	own bool
	// sub: served on a subscription signed in in magpie, not a key; a
	// Claude account only for Claude Code, which alone may use it safely
	sub bool
}

// Field is one tunable setting of an agent. Set with an empty value puts
// the field back to the agent's own default: anything magpie wired in (the
// gateway as a provider, its model catalog) comes out and the key is removed.
type Field struct {
	Key     string
	Label   string
	Get     func() string
	Set     func(string) error
	Options func(cur map[string]string) []Option
	// ChoicesOnly restricts user selections to options offered by the
	// current model. Its file can retain another model's choice.
	ChoicesOnly bool
	stored      func() string
	// Quiet fields are left out of listings while empty.
	Quiet bool
	// Own fields are the user's own settings of the agent's, never
	// magpie's wiring: magpie writes one only when the user picks it, so
	// Disconnect, Reapply and a restore leave it as it is, and a profile
	// neither keeps nor writes it. A value the user then sets in the agent
	// itself stays theirs.
	Own bool
}

// Agent is one supported coding agent.
type Agent struct {
	ID      string
	Name    string
	Icon    string // bundled icon name (internal/gui/assets/icons)
	Aliases []string
	Bin     string // executable name, used for detection
	Dir     string // config directory, used for detection
	Path    string // config file magpie edits
	// Plugin is the spec of the plugin that adds this agent (plugged.go),
	// "" for magpie's own
	Plugin string
	Fields []Field
	Native *NativeConnection
	// Notice, if set, is advice worth showing after a change: agents that
	// read their config once at start-up need a restart to see it.
	Notice func() string
	// UA is what the agent's User-Agent begins with, lower-case: how the
	// gateway tells its requests from others'
	UA []string
	// ListsModels: the agent's own model menu is magpie's models as picked
	// on the Agents page for it (settings.HiddenModels, PickedModels),
	// though no field of its picks among the catalog.
	ListsModels bool
	// Sync, for an agent that reads magpie's models from a file of its own
	// rather than asking the gateway, rewrites that list as the catalog is
	// now — where magpie wrote one; nothing else changes (see SyncCatalog).
	Sync func() error
	// ListOnly: Sync does nothing but bring a block of magpie's name in the
	// agent's files up to the catalog. A catalog sync runs it only while
	// the agent is connected (Wired), as its switch on the Agents page
	// says: switched off, nothing of magpie's writes its files. A custom
	// provider the user named magpie in the agent, with a few models picked
	// by hand (yyddbds on Discord, Xiaomi MiMo), was written over with the
	// whole catalog at every start. A list magpie wrote while connected
	// waits, while the agent runs a model of its own, until a model of
	// magpie's is picked again.
	ListOnly bool
	// Unwire takes magpie out of an agent's config and puts back what the
	// stash kept: the endpoint, provider and model the user had.
	// Disconnect runs it before the fields' defaults.
	Unwire func() error
	// Restore, for an agent whose files magpie copied aside before its
	// first write (beforeMagpie), puts them back as they were where what
	// Disconnect left says the same. Disconnect runs it last.
	Restore func() error
	// Beside reports an agent wired to magpie beside its own models, now
	// on one of its own: still connected, and a pick in the agent rather
	// than drift (#2424).
	Beside func() bool
	// RenameRefs, for an agent whose config names magpie's models beyond
	// its fields (Pi's enabledModels), moves those names off provider from
	// onto to, the rest of each kept; it answers whether any moved. The
	// fields themselves are RenameProvider's.
	RenameRefs func(from, to string) (bool, error)
	// Check, for an agent magpie wires in beyond its model field, says what
	// of that wiring is gone while the model is still one of magpie's —
	// something else rewrote the config — or "" when it is all there
	// (see Drift).
	Check func() string
	// Launch, for an agent that takes the gateway only from its
	// environment, is the command that starts it on magpie, while it is on
	// one of magpie's models; "" otherwise.
	Launch func() string
	// Typed, for such an agent, is what the user types in a new terminal
	// to start it on magpie, a function magpie gave their shells;
	// "" when there is none, and Launch is the way.
	Typed func() string
	// Start, for such an agent, is what `magpie <id> run` starts it with:
	// its command, the variables and its model flag, the model "" while
	// it isn't on magpie's, when it starts as it is.
	Start func() Starting
	// Spelled, when set, says whether a value of the agent's fields is
	// spelled as one of magpie's there (prefixed: it starts with
	// "magpie/", its provider in the agent): one that isn't is a model of
	// one of the agent's own providers, never magpie's, even when magpie
	// has a provider of the same name (#835).
	Spelled func(v string) bool
	// Telemetry, when set, turns the agent's own telemetry to its vendor
	// off in its config (telemetry.go). It is not a field: a profile
	// saved before would turn it back on.
	Telemetry *Telemetry
}

// SharedName is the agent's display name for shared Library and Sessions views.
func (a *Agent) SharedName() string { return a.Name }

// Detected reports whether the agent seems to be installed or configured.
func (a *Agent) Detected() bool {
	// a file where the agent keeps its folder is another tool's, and the
	// agent can't be here: it couldn't make its folder
	if a.Dir != "" && Taken(a.Dir) {
		return false
	}
	if _, ok := statKind(a.Path); ok {
		return true
	}
	if a.Dir != "" && agentDir(a.Dir) {
		return true
	}
	if a.Bin != "" && binAt(a.Bin) != "" {
		return true
	}
	return false
}

// binAt is where the agent's command name is, as magpie runs it: on
// magpie's own PATH, else, on Windows, where a terminal opened now finds it
// or a user's tools are installed (proc.FindTool: the registry's PATH now,
// ~/.local/bin, npm's, bun's, Volta's, pnpm's). Windows has no login shell
// to lend magpie its PATH (proc.UserPath does nothing there), so a magpie
// started before Claude Code's installer put claude.exe in ~/.local/bin
// and added that to the user's PATH, or a self-update restarting with the
// PATH it had then, never listed it, while the sign-in, which asked
// FindTool, found it (#839, #1482). A mise wrapper script found there is
// given as the program it runs (proc.LookPath). Linux and macOS are no
// different when magpie is started from a desktop launcher: its PATH has no
// ~/.local/bin, where the official Antigravity CLI installer puts agy
// (Xuanwo on X). "" when it is in none.
func binAt(name string) string {
	if p, err := proc.LookPath(name); err == nil {
		return p
	}
	return proc.FindTool(name)
}

// agentDir reports whether p is a folder an agent itself made. Skill
// installers (npx skills and the like) make <folder>/skills for every agent
// they know, installed or not; a folder holding nothing else is theirs.
func agentDir(p string) bool {
	es, err := os.ReadDir(p)
	if err != nil {
		return isDir(p)
	}
	if len(es) == 0 {
		return true
	}
	for _, e := range es {
		if n := e.Name(); n != "skills" && n != ".DS_Store" && !(e.IsDir() && leftover[strings.ToLower(n)]) {
			return true
		}
	}
	return false
}

// leftover are the folders an agent writes as it runs, not as it is set
// up, and that stay behind when it is uninstalled: ~/.codebuddy holding
// only logs/ and diagnostics/, ~/.qwen's debug/ (#1495, v5tech). A folder
// holding only these (and skills) is no sign the agent is here. A file of
// the same name, or anything else beside them, still is.
var leftover = map[string]bool{"logs": true, "log": true, "debug": true, "diagnostics": true, "cache": true}

// Taken reports whether something that isn't a folder is where the folder
// p, or one it is in, would be: nothing can be written under it.
func Taken(p string) bool {
	for d := filepath.Clean(p); ; {
		if dir, ok := statKind(d); ok {
			return !dir
		}
		up := filepath.Dir(d)
		if up == d {
			return false
		}
		d = up
	}
}

// Field looks a field up by key, in any case, as Find looks an agent up
// (magpie codex Model was written as the model).
func (a *Agent) Field(key string) *Field {
	for i := range a.Fields {
		if strings.EqualFold(a.Fields[i].Key, key) {
			return &a.Fields[i]
		}
	}
	for i := range a.Fields {
		if strings.EqualFold(a.Fields[i].Label, key) { // `magpie gemini auth …`: the label as shown
			return &a.Fields[i]
		}
	}
	return nil
}

// Values reads every field.
func (a *Agent) Values() map[string]string { return a.values(false) }

// A reconnect must compare and restore what the file held even when the
// selected model couldn't use it and the picker showed Default.
func (a *Agent) values(stored bool) map[string]string {
	m := make(map[string]string, len(a.Fields))
	for _, f := range a.Fields {
		read := f.Get
		if stored && f.stored != nil {
			read = f.stored
		}
		m[f.Key] = read()
	}
	return m
}

// Picks are the options f's picker offers: all of them, unless the user
// asked a's pickers to offer magpie's models alone (#1642, MizuIro-H). Then
// a field that picks among magpie's catalog leaves out the models the agent
// reaches on its own (DeepSeek Harness's DeepSeek ones), but for its
// default and the one it is set to.
func (a *Agent) Picks(f Field, cur map[string]string) []Option {
	opts := f.Options(cur)
	if !provider.OwnModelsHidden(a.ListsFor()) || !slices.ContainsFunc(opts, func(o Option) bool { return o.Ref != "" }) {
		return opts
	}
	return slices.DeleteFunc(slices.Clone(opts), func(o Option) bool { return Own(o) && o.Value != cur[f.Key] })
}

// Own reports whether o is a model the agent reaches on its own, not one of
// magpie's catalog: what Picks leaves out on the user's word. One magpie's
// list shows the agent too (Served) is the list's to show or not.
func Own(o Option) bool { return o.Ref == "" && o.Value != "" && !o.Served }

// OwnModels reports whether one of a's pickers that picks among magpie's
// catalog offers models of the agent's own too, which Picks can leave out.
func (a *Agent) OwnModels(cur map[string]string) bool {
	for _, f := range a.Fields {
		opts := f.Options(cur)
		if slices.ContainsFunc(opts, func(o Option) bool { return o.Ref != "" }) && slices.ContainsFunc(opts, Own) {
			return true
		}
	}
	return false
}

// Detected returns the agents present on this machine, in display order.
func Detected() []*Agent { return DetectedIn(All()) }

// DetectedIn is Detected among all, a list of All() the caller has built
// already: a page that lists the agents and looks them up by name builds
// All once, not once for each.
func DetectedIn(all []*Agent) []*Agent {
	var out []*Agent
	for _, a := range all {
		if a.Detected() {
			out = append(out, a)
		}
	}
	return out
}

// Find resolves a user-typed name (id, alias, or unique prefix).
func Find(q string) (*Agent, error) { return FindIn(All(), q) }

// FindIn is Find among all, a list of All() the caller has built already.
func FindIn(all []*Agent, q string) (*Agent, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	var prefix []*Agent
	for _, a := range all {
		if strings.EqualFold(a.ID, q) { // codex@wsl:Ubuntu
			return a, nil
		}
		for _, al := range a.Aliases {
			if al == q {
				return a, nil
			}
		}
		if strings.HasPrefix(a.ID, q) || strings.HasPrefix(strings.ToLower(a.Name), q) {
			prefix = append(prefix, a)
		}
	}
	switch len(prefix) {
	case 1:
		return prefix[0], nil
	case 0:
		return nil, fmt.Errorf("unknown agent %q (try: %s)", q, strings.Join(ids(all), ", "))
	}
	return nil, fmt.Errorf("%q is ambiguous: %s", q, strings.Join(ids(prefix), ", "))
}

func ids(as []*Agent) []string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = a.ID
	}
	sort.Strings(s)
	return s
}

// Spell puts a value typed for field key the way this agent spells it: a
// catalog model is "copilot/gpt-6" in some agents and "magpie/copilot/gpt-6"
// in others, and either is taken in both. A value the picker offers as is
// stays, and so does one it doesn't know (a model the agent reaches on its
// own that isn't listed); a "magpie/…" value the catalog doesn't have is an
// error rather than a model the agent would ask its own vendor for, and so
// is one of magpie's the agent isn't shown (notOffered). The
// agent's suffix after the model (SplitSuffix) stays as typed, and so does
// a list of models, the user's own.
func (a *Agent) Spell(key, v string) (string, error) {
	f := a.Field(key)
	if f == nil || f.Options == nil || v == "" {
		return v, nil
	}
	opts := f.Options(a.Values())
	for _, o := range opts {
		if o.Value == v {
			return v, nil
		}
	}
	ref, prefixed := strings.CutPrefix(v, magpieID+"/")
	// a provider renamed since (a profile saved before) is the same one
	refs := []string{ref}
	if r := provider.RenamedRef(ref); r != ref {
		refs = append(refs, r)
	}
	// a found group by its id before (group/auto-<slug>) is its auto/<model>
	if r := provider.PublicRef(ref); r != ref {
		refs = append(refs, r)
	}
	for _, r := range refs {
		for _, o := range opts {
			if o.Ref != "" && o.Ref == r {
				return o.Value, nil
			}
		}
	}
	if prefixed {
		return "", fmt.Errorf("%s isn't a model in magpie's catalog (magpie models lists them)", ref)
	}
	if err := a.notOffered(ref, opts); err != nil {
		return "", err
	}
	return v, nil
}

// notOffered refuses a value that names one of magpie's models, or one of
// its providers or routing groups, that the agent isn't shown: kept from
// the agent (magpie visible, a model not ticked for it) or not on its
// provider's list yet (a remote magpie's group added there since the list
// was fetched). Taken as the agent's own, Pi read remote/group/smart as
// its own provider "remote" and model "group/smart", and was taken out of
// magpie for a provider it doesn't have (#2376). A provider id the agent's
// own models go by too (openai/… in Pi) stays the agent's.
func (a *Agent) notOffered(ref string, opts []Option) error {
	pid, model, ok := strings.Cut(ref, "/")
	if !ok || pid == "" || model == "" {
		return nil
	}
	if slices.ContainsFunc(opts, func(o Option) bool { return Own(o) && strings.HasPrefix(o.Value, pid+"/") }) {
		return nil
	}
	ids := []string{ref, provider.RenamedRef(ref), provider.PublicRef(ref)}
	shown, _ := provider.CatalogFor(a.ListsFor())
	if slices.ContainsFunc(shown, func(e provider.Entry) bool { return slices.Contains(ids, e.ID) }) {
		return nil // shown the agent: a field may offer fewer (Claude Desktop's tiers)
	}
	for _, e := range provider.Catalog() {
		if slices.Contains(ids, e.ID) {
			return fmt.Errorf("%s is one of magpie's models, but %s isn't shown it: magpie models %s says why, and magpie visible %s all shows it every model", ref, a.Name, a.ID, a.ID)
		}
	}
	if pid+"/" == provider.GroupPrefix || provider.IsGroupRef(ref) {
		return fmt.Errorf("magpie has no routing group %s (magpie models lists them)", ref)
	}
	if p, err := provider.Find(pid); err == nil && (p.ID == pid || slices.Contains(p.Was, pid)) {
		return fmt.Errorf("%s's model list has no %s: magpie provider refresh %s fetches the list again (or add the model to it in its editor), and magpie models %s lists what %s is shown", p.ID, model, p.ID, a.ID, a.Name)
	}
	return nil
}

// atomic makes each of an agent's field sets, and its Sync, one edit of the
// files at paths: one that fails part way puts them all back as they were.
func atomic(a *Agent, paths ...string) *Agent {
	for i := range a.Fields {
		if set := a.Fields[i].Set; set != nil {
			a.Fields[i].Set = func(v string) error {
				return edit.Atomically(func() error { return set(v) }, paths...)
			}
		}
	}
	if sync := a.Sync; sync != nil {
		a.Sync = func() error { return edit.Atomically(sync, paths...) }
	}
	if unwire := a.Unwire; unwire != nil {
		a.Unwire = func() error { return edit.Atomically(unwire, paths...) }
	}
	return a
}
