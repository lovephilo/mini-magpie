package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// The gateway knows each agent's requests by what this package says of it.
func init() {
	usage.Agents = func() []usage.Known {
		home, _ := homes()
		var out []usage.Known
		for _, a := range ClientsIn(builtins(home)) {
			out = append(out, usage.Known{ID: a.ID, Name: a.Name, Names: append([]string{a.ID}, a.Aliases...), UA: a.UA})
		}
		return out
	}
}

// others are clients that reach the gateway without being agents magpie
// sets up: known only by their requests, to be drawn with a logo.
var others = []*Agent{
	{ID: "magpie", Name: "magpie", Icon: "magpie", UA: []string{"magpie"}},
	{ID: "curl", Name: "curl", Icon: "curl", UA: []string{"curl"}},
	// PI-Desktop (vastsa/PI-Desktop) runs Pi's own library, which says
	// "pi (…)"; given a User-Agent of its own in its provider's settings
	// ("pi-desktop/0.1.0"), it is told apart from Pi by that name, which
	// Pi's "pi-" would take otherwise (#1966, dgmico)
	{ID: "pi-desktop", Name: "PI-Desktop", Icon: "pi", UA: []string{"pi-desktop"}},
	// FlowDown (wiki.qaq.flow) and Bob (com.hezongyidev.Bob) set no
	// User-Agent of their own: FlowDown's sources have none, and Bob's
	// requests go out through the system's networking, which names the
	// app's executable first ("FlowDown/<build> CFNetwork/… Darwin/…").
	// Icons are the apps' own App Store icons (#shannnnnks on X).
	{ID: "flowdown", Name: "FlowDown", Icon: "flowdown-color", UA: []string{"flowdown"}},
	{ID: "bob", Name: "Bob", Icon: "bob-color", UA: []string{"bob/"}},
	// DimCode (dimcode.dev) says "DimCode/<version>", or "DimAgent/<version>"
	// to a provider set to send its identity (npm's dimagent 0.5.29,
	// resolveDimOAuthIdentityHeaders). It is arcships' own app, apart from
	// the Dim alpha magpie starts (dim.go); dimcode.dev's favicon is the
	// same mark as dim-color. Unknown, it read as the cube and "DimAgent"
	// on a Docker magpie's Routing page (Yayoi_no_yume on X)
	{ID: "dimcode", Name: "DimCode", Icon: "dim-color", UA: []string{"dimagent", "dimcode"}},
	// Kimi Code Desktop runs Kimi Code's engine on ~/.kimi-code, so it
	// reaches magpie through Kimi Code's config, under a client name of
	// its own ("kimi-code-desktop/…", jiabubu on Discord). Its icon is the
	// app's own, from KimiCode-1.2.1-win-x64.exe's build/icon.ico.
	{ID: "kimi-code-desktop", Name: "Kimi Code Desktop", Icon: "kimi-code-desktop", UA: []string{"kimi-code-desktop"}},
	// A Raft client can still be identified in gateway requests.
	{ID: "raft", Name: "Raft", Icon: "generic"},
	// Magpie Memory reading conversations into memories: its requests are
	// made as memdistill.Agent, by its token and never a User-Agent, and
	// drawn with the brain the Library's Memory tab has (the owner, 11-12)
	{ID: "memory", Name: "Memory", Icon: "memory"},
}

// Clients is everyone whose requests the gateway knows by name: every
// agent, detected or not, and the others. It is what the Usage and
// Routing views draw a request's client with.
func Clients() []*Agent { return ClientsIn(All()) }

// ClientsIn is Clients among all, a list of All() the caller has built
// already.
func ClientsIn(all []*Agent) []*Agent {
	out := make([]*Agent, 0, len(all)+len(others))
	for _, a := range all {
		if !a.Nested {
			out = append(out, a)
		}
	}
	return append(out, others...)
}

// All lists the built-in Pi agent and the agents installed plugins add.
func All() []*Agent {
	home, _ := homes()
	own := builtins(home)
	return append(own, pluggedAgents(home, own, nil)...)
}

func homes() (home, cfg string) {
	home, _ = os.UserHomeDir()
	cfg = appdir.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	return home, cfg
}

// builtins are the agents magpie wires on this machine itself.
func builtins(home string) []*Agent { return []*Agent{pi(home)} }

// Starter is the agent on this machine typed as q, by its id or an alias
// (no prefix: every argument after it is the agent's), that magpie starts
// from the command line (Agent.Start); nil for none.
func Starter(q string) *Agent {
	for _, a := range All() {
		if a.Start == nil {
			continue
		}
		if strings.EqualFold(a.ID, q) || slices.Contains(a.Aliases, strings.ToLower(q)) {
			return a
		}
	}
	return nil
}

// ---- accessors -------------------------------------------------------------

func jsonGet(path, key string) func() string {
	return func() string { v, _ := edit.GetJSON(path, key); return v }
}

// usesMagpie reports whether any of the values is a magpie/… reference.
func usesMagpie(vals ...string) bool {
	for _, v := range vals {
		if strings.HasPrefix(v, magpieID+"/") {
			return true
		}
	}
	return false
}

// prefixed is an agent's Spelled whose values of magpie's are all
// magpie/<ref>, as its provider/model names them.
func prefixed(v string) bool { return strings.HasPrefix(v, magpieID+"/") }

// pair joins a provider field and a model field into one "provider/model"
// value, which is how OpenCode already spells it and how people think of it.
func pairGet(get func(string) (string, bool), pKey, mKey string) func() string {
	return func() string {
		p, _ := get(pKey)
		m, _ := get(mKey)
		switch {
		case m == "":
			return ""
		case p == "":
			return m
		}
		return p + "/" + m
	}
}

func pairSet(set func(...edit.KV) error, pKey, mKey string) func(string) error {
	return func(v string) error {
		p, m, ok := strings.Cut(v, "/")
		if !ok || p == "" || m == "" {
			return fmt.Errorf("expected provider/model, got %q", v)
		}
		return set(edit.KV{Path: pKey, Value: p}, edit.KV{Path: mKey, Value: m})
	}
}

func hostOf(u string) string { return provider.HostOf(u) }

// ---- option builders -------------------------------------------------------

func options(models []catalog.Model, prefix string) []Option {
	out := make([]Option, 0, len(models))
	for _, m := range models {
		out = append(out, Option{Value: prefix + m.ID, Note: m.Name, Icon: modelIcon(m.Provider, m.ID)})
	}
	return out
}

func static(vals ...string) []Option {
	out := make([]Option, len(vals))
	for i, v := range vals {
		out[i] = Option{Value: v}
	}
	return out
}

// ownOptions lists provider/model pairs an agent reaches on its own: the
// providers in its auth file, plus whatever the current value already uses.
func ownOptions(authFile string, cur string, extra ...string) []Option {
	return ownOptionsFrom(nil, authFile, cur, extra...)
}

// ownOptionsFrom is ownOptions for an agent with a model registry of its
// own (Pi, omp: nativemodels.go): a provider's models are the registry's
// when it has them, else models.dev's, and for openai-codex, which
// models.dev doesn't list, Codex CLI's (#709).
func ownOptionsFrom(native func(p string) []catalog.Model, authFile string, cur string, extra ...string) []Option {
	set := map[string]bool{}
	for _, p := range extra {
		set[p] = true
	}
	if p, _, ok := strings.Cut(cur, "/"); ok && p != magpieID {
		set[p] = true
	}
	if b, err := readOwnAuth(authFile); err == nil {
		var m map[string]json.RawMessage
		if json.Unmarshal(b, &m) == nil {
			for k := range m {
				set[k] = true
			}
		}
	}
	providers := make([]string, 0, len(set))
	for p := range set {
		providers = append(providers, p)
	}
	sort.Strings(providers)
	var out []Option
	for _, p := range providers {
		if native == nil {
			out = append(out, ownBuilt.shared(p, func() []Option { return ownProvider(nil, p) })...)
		} else {
			out = append(out, ownProvider(native, p)...)
		}
	}
	return out
}

// ownBuilt is ownProvider's options built last per provider, for agents
// without a registry of their own: Goose's model field asked them each
// poll, for the picker and again for Drift, each provider's models made
// into options anew, 20 MB of forty polls with real accounts.
var ownBuilt stampedLists[Option]

// ownProvider is the options of one provider an agent reaches on its own.
func ownProvider(native func(p string) []catalog.Model, p string) []Option {
	name := catalog.ProviderName(p)
	if name == "" {
		name = nativeProviderNames[p]
	}
	if name == "" {
		name = p
	}
	var ms []catalog.Model
	if native != nil {
		ms = native(p)
	}
	if len(ms) == 0 {
		ms = catalog.Provider(p)
	}
	if len(ms) == 0 {
		ms = codexServed(p)
	}
	opts := group(name, options(ms, p+"/"))
	ic := providerIcon(p)
	for i := range opts {
		opts[i].GroupIcon = ic
		// asked of the vendor on the agent's own sign-in or key: picked on
		// a connected agent it takes the agent off magpie, which the
		// picker says and asks first (maxleebeta: Pi's own OpenCode Go
		// model turned 「接入」 off, with nothing said)
		opts[i].Direct = name
	}
	return opts
}

// ---- agents ----------------------------------------------------------------

// magpieProviderJSONAt is magpieProviderJSONFor for an agent that reaches
// openCodeLimit is a model's limit as OpenCode is told it. OpenCode's
// limit has three sizes (packages/schema/src/config/provider.ts, and
// OpenCode 1's models.dev schema): context, the window prompt and
// reply share; input, the most a prompt may hold, which it compacts by
// (core's session/compaction.ts inputWindow, the least of the two;
// OpenCode 1's isOverflow takes it over context less output); and
// output. m.Context is the prompt's, models.dev's input limit where it
// gives one, so a model with both is told both as models.dev gives them:
// gpt-6.2-sol's {context:1050000, input:922000, output:128000}, where
// OpenCode was told the input limit as its context and no input
// (Nepsama1337 on X). A window with no larger context beside it in
// models.dev (one the user typed, one a vendor's list gives) is the
// context alone, as before.
func openCodeLimit(m catalog.Model) map[string]any {
	if whole := catalog.WholeOf(m.ID, m.Context); whole > m.Context {
		return map[string]any{"context": whole, "input": m.Context, "output": maxTokens(m)}
	}
	return map[string]any{"context": m.Context, "output": maxTokens(m)}
}

// openCodeKinds are the input kinds OpenCode's config takes for a model
// (its modalities enum, models.dev's words).
var openCodeKinds = []string{"text", "image", "audio", "video", "pdf"}

// openCodeInputs is a model's input as OpenCode is told it: text, image
// when it sees, and the audio, video and pdf its source listed (Gemini's,
// Parlevent_ on X: OpenCode was told text and image alone), in OpenCode's
// order. nil, nothing said, for a model that takes text alone, as before.
func openCodeInputs(m catalog.Model) []string {
	var in []string
	for _, k := range openCodeKinds {
		switch {
		case k == "text":
		case k == "image" && m.Images:
		case k != "image" && slices.Contains(m.InputModalities, k):
		default:
			continue
		}
		in = append(in, k)
	}
	if len(in) == 1 {
		return nil
	}
	return in
}

// magpieProviderJSONAt builds a provider block for the given gateway URL.
func magpieProviderJSONAt(shape, catalog, gw string) any {
	models := magpieModels(catalog) // the catalog is the agent's
	switch shape {
	case "opencode":
		// models in the order magpieModels has them (#4575): OpenCode lists
		// the models in the file's key order, and a map's keys marshal
		// sorted — the variants under each kept theirs since #713
		ms := orderedJSON{}
		for _, m := range models {
			e := map[string]any{"name": m.Name}
			// modalities alone says a model takes images: OpenCode 1 takes
			// its image input from them, and its attachment flag, which
			// nothing of OpenCode 1.18 reads, is a legacy field OpenCode 2
			// drops with a WARN per model on every load (#2209)
			if in := openCodeInputs(m); in != nil {
				e["modalities"] = map[string]any{"input": in, "output": []string{"text"}}
			}
			// without it OpenCode doesn't know when to compact, and a
			// group's context (magpie group set … context=) never reaches
			// it; an output of 0 is OpenCode's own default
			if m.Context > 0 {
				e["limit"] = openCodeLimit(m)
			}
			if openCodeReasons(m) {
				e["reasoning"] = true
			}
			e["variants"] = openCodeVariants(m.Efforts, m.CodexFast)
			// OpenCode counts a session's cost by it, in USD per million
			// tokens (models.dev's cost; OpenCode 2.0.25 reads input,
			// output, cache_read, cache_write), and counted 0 without it
			if p := m.Price; p != nil {
				e["cost"] = map[string]any{"input": p.Input, "output": p.Output, "cache_read": p.CacheRead, "cache_write": p.CacheWrite}
			}
			ms = append(ms, jsonPair{m.ID, e})
		}
		// setCacheKey: without it OpenCode sends no prompt_cache_key, and an
		// upstream that caches by it misses every turn (#5468): OpenCode
		// 2.1.4 and later read it as compatibility.supportsPromptCacheKey
		// (v1/config/migrate.ts) and send the session's prompt_cache_key,
		// OpenCode 1 its camelCase promptCacheKey (the gateway's
		// cacheKeyCamel), and 2.0.25 leaves it be. A setCacheKey of the
		// user's own stays (openCodeKept)
		return map[string]any{"npm": "@ai-sdk/openai-compatible", "name": "magpie",
			"options": map[string]any{"baseURL": gw + "/v1", "apiKey": openCodeKeyAt(catalog, gw), "setCacheKey": true}, "models": ms}
	case "pi":
		return piProviderOn(models, gw, "")
	}
	return nil
}

// piBlockKept is theirsKept for magpie's provider in a Pi models.json at
// path, where a sendSessionAffinityHeaders the file already has, the
// user's own or pi-cache-optimizer's (#1103), stays as it is, as does a
// model's maxTokens the user typed there (piOutputsKept), and an api they
// set for the provider or a model (piAPIsKept).
func piBlockKept(path string, value func() any) func() any {
	return theirsKept(path, "providers."+magpieID, func() any {
		v := value()
		piOutputsKept(path, v)
		piAPIsKept(path, v)
		if _, set := edit.GetJSON(path, "providers."+magpieID+".compat.sendSessionAffinityHeaders"); !set {
			return v
		}
		if m, ok := v.(map[string]any); ok {
			if c, ok := m["compat"].(map[string]any); ok {
				delete(c, "sendSessionAffinityHeaders")
				if len(c) == 0 {
					delete(m, "compat")
				}
			}
		}
		return v
	}, "models")
}

// piAsked removes the Gemini API from Pi's catalog. Hosts of Pi's SDK can
// provide a custom fetch, which the Google adapter cannot stream with.
func piAsked(m catalog.Model) catalog.Model {
	m.APIs = slices.DeleteFunc(slices.Clone(m.APIs), func(a string) bool { return a == string(provider.Gemini) })
	return m
}

// piModelJSON is one of magpie's models as an entry of Pi's models.json.
// native selects the model's preferred gateway API (its own api and
// baseUrl); without it the model is left on the provider's
// openai-completions (Pencil, pencil.go).
func piModelJSON(m catalog.Model, gw string, native bool) map[string]any {
	return piModelOn(m, gw, native, "")
}

// piModelOn is piModelJSON for a provider block whose api the user picked
// in Pi's row (piProtocolField): on is that api, every model asked on it,
// "" for each on its own as piModelJSON has it. A model on the provider's
// api names none of its own; on anthropic-messages each names the gateway's
// root, as Anthropic's SDK adds the /v1 the provider's baseUrl has.
func piModelOn(m catalog.Model, gw string, native bool, on string) map[string]any {
	// reasoning lets Pi offer its thinking levels for the model: as
	// /v1/models says it (provider.Entry.Thinks), so one that thinks with
	// no levels magpie knows (Trae CN's kimi-k3-max, #2380) is offered
	// Pi's own off to high, which the gateway fits to the model, where
	// it had off alone
	e := map[string]any{"id": m.ID, "name": m.Name, "reasoning": m.Reasoning || len(m.Efforts) > 0}
	// each model is asked on the API its provider speaks natively,
	// so the gateway relays what Pi sent as it is instead of
	// translating Chat. One served on OpenAI's Responses API alone,
	// or best there (a ChatGPT sign-in, GPT on OpenAI's API or
	// Copilot's), goes to baseUrl/responses; one on Anthropic's
	// Messages API alone to the gateway's /v1/messages (Anthropic's
	// SDK adds the /v1). A Claude that thinks only adaptively is
	// told so: Pi would otherwise ask it for a thinking budget,
	// which it turns away. So are GLM-5.2/5.3 and Gemini 3 and
	// later, whose xhigh and max pi-ai's budget clamps to high
	// (gateway.AsksAdaptively, as dsh's; #6778).
	switch {
	case on == "openai-completions":
	case on == "openai-responses":
		e["compat"] = map[string]any{"supportsStrictMode": true}
	case on == "anthropic-messages":
		e["api"], e["baseUrl"] = on, gw
		if gateway.AsksAdaptively(m.ID) {
			e["compat"] = map[string]any{"forceAdaptiveThinking": true}
		}
	case !native:
	case slices.Contains(m.APIs, string(provider.Responses)):
		// strict left out of a tool of a turn asked there is taken as a
		// strict-mode schema, every property required, optional ones
		// filled (#3055): pi-ai says strict: false on an ordinary tool
		// only when the model's compat says so
		e["api"] = "openai-responses"
		e["compat"] = map[string]any{"supportsStrictMode": true}
	case slices.Contains(m.APIs, string(provider.Anthropic)):
		e["api"], e["baseUrl"] = "anthropic-messages", gw
		if gateway.AsksAdaptively(m.ID) {
			e["compat"] = map[string]any{"forceAdaptiveThinking": true}
		}
	case slices.Contains(m.APIs, string(provider.Gemini)):
		e["api"], e["baseUrl"] = "google-generative-ai", gw+"/v1beta"
	}
	if m.Images {
		e["input"] = []string{"text", "image"}
	}
	// the api it is asked on, its own or the provider's
	api := e["api"]
	if api == nil && on != "" {
		api = on
	}
	if levels := piThinkingLevels(m.Efforts, api == "anthropic-messages" && gateway.ThinksOnlyWhenAsked(m.ID)); levels != nil {
		// on google-generative-ai Pi resolves a level through the map to
		// one of Gemini's four (pi-ai's resolveGoogleThinkingLevel) and
		// throws before sending on any other name, so a level the model
		// calls something else (xhigh, max) is hidden there (#3282)
		if e["api"] == "google-generative-ai" {
			for l, v := range levels {
				if s, ok := v.(string); ok && l != "off" && !slices.Contains([]string{"minimal", "low", "medium", "high"}, strings.ToLower(s)) {
					levels[l] = nil
				}
			}
		}
		e["thinkingLevelMap"] = levels
	}
	// without it Pi takes every model for a 128K one, and compacts
	// a 272K or 922K one long before it has to
	if m.Context > 0 {
		e["contextWindow"] = m.Context
	}
	// without it Pi caps every reply at 16384 tokens, a model
	// that can write 128K included
	if m.Output > 0 {
		e["maxTokens"] = maxTokens(m)
	}
	// Pi shows a call's cost by it, and weighs warming a model's cache by
	// it and promptCache (#781): without either it warms nothing
	if m.Price != nil {
		e["cost"] = map[string]any{"input": m.Price.Input, "output": m.Price.Output, "cacheRead": m.Price.CacheRead, "cacheWrite": m.Price.CacheWrite}
	}
	if c := piPromptCache(api, m.ID); c != nil {
		e["promptCache"] = c
	} else if native && (api == nil || api == "openai-completions") {
		// a routing group has no api of its own (a Messages-only group stays
		// on Chat, provider.GroupAPI), and went out with no promptCache, which
		// stops Pi's cacheWarming with "cache lifetime unavailable" (#5037)
		// — while whatever Claude member it picks has the gateway's own
		// translation marking the request ephemeral for five minutes
		// (addedMark). That short lifetime the group declares; long stays
		// out, the gateway marks an hour only where a session's turns are
		// often far apart, so it isn't always true.
		if provider.GroupHasNative(m.ID, provider.Anthropic) {
			e["promptCache"] = map[string]any{"short": 300}
		}
	}
	return e
}

// piPromptCache is how long, in seconds, the vendor keeps a model's prompt
// cache for each of Pi's retention tiers, at the short end of what it
// publishes; nil where magpie doesn't relay Pi's request as it is, or the
// vendor's lifetime isn't known. Claude on Anthropic's Messages API keeps
// one 5 minutes, or an hour asked with a 1h cache_control (Pi's long); GPT
// on OpenAI's Responses API keeps one in memory 5 to 10 minutes, and only
// some models offer the 24h retention, so long is left out. A Claude
// subscription runs through Claude Code, which caches on its own: no api is
// set for it, and none is declared.
func piPromptCache(api any, id string) map[string]any {
	name := strings.ToLower(id[strings.LastIndex(id, "/")+1:])
	switch {
	case api == "anthropic-messages" && strings.HasPrefix(name, "claude"):
		return map[string]any{"short": 300, "long": 3600}
	case api == "openai-responses" && strings.HasPrefix(name, "gpt"):
		return map[string]any{"short": 300}
	}
	return nil
}

// openCodeVariants are the reasoning levels OpenCode offers for a model of
// magpie's, each asking the gateway for that effort as reasoning_effort
// (@ai-sdk/openai-compatible's reasoningEffort). OpenCode 1.x offers none
// for a model the config doesn't mark as reasoning, and adds these. OpenCode
// 2 makes low, medium and high for every model of an openai-compatible
// provider whose config names no variants (packages/core/src/variant.ts,
// config/plugin/provider.ts), so a model whose levels are none/high/max, or
// go past high to xhigh and max, or that has none, was offered levels it
// doesn't have and not the ones it has. A model without levels gets an
// empty set, which OpenCode 2 takes as none rather than guessing. They are
// written weakest first: OpenCode and OpenChamber list a model's variants in
// the object's key order, and a map had them alphabetical — default, high,
// low, max, medium, ultra, xhigh (#713).
//
// A model Codex's /fast is asked of (catalog.Model.CodexFast) has each level
// again fast after them, low-fast to xhigh-fast, or fast alone when it has
// none (#2379): OpenCode has no /fast, and a variant is one pick, level and
// tier together.
func openCodeVariants(efforts []string, fast bool) orderedJSON {
	out := orderedJSON{}
	for _, e := range gateway.ByStrength(efforts) {
		if !slices.ContainsFunc(out, func(p jsonPair) bool { return p.k == e }) {
			out = append(out, jsonPair{e, openCodeVariant(e)})
		}
	}
	if !fast {
		return out
	}
	if len(out) == 0 {
		return orderedJSON{{openCodeFast, openCodeVariant(openCodeFast)}}
	}
	for _, p := range slices.Clone(out) {
		k := p.k + "-" + openCodeFast
		out = append(out, jsonPair{k, openCodeVariant(k)})
	}
	return out
}

// openCodeFast is the name of a fast variant, alone or after a level's.
const openCodeFast = "fast"

// openCodeVariant is the variant magpie writes under name: a level asked as
// reasoning_effort (@ai-sdk/openai-compatible's reasoningEffort, which
// OpenCode 2 reads too), and a fast one asks for priority processing too,
// in the words Codex's /fast sends it: service_tier "priority". Each
// OpenCode puts that on the request its own way: OpenCode 1 hands a variant's
// options to @ai-sdk/openai-compatible under the provider's name, which
// sends the ones it doesn't know, service_tier among them, as they are;
// OpenCode 2 sends what extraBody holds (packages/core/src/v1/config/
// provider-options.ts) and drops a key it doesn't know. Checked with
// OpenCode 2.0.25 against a fake server: service_tier alone, or
// serviceTier, never reached it; with extraBody it went as
// "service_tier":"priority" beside reasoning_effort. OpenCode 1 sends
// extraBody on as a field of its own, which the gateway drops when it asks
// the ChatGPT backend on Responses.
func openCodeVariant(name string) map[string]any {
	level, fast := strings.CutSuffix(name, "-"+openCodeFast)
	if name == openCodeFast {
		level, fast = "", true
	}
	v := map[string]any{}
	if level != "" {
		v["reasoningEffort"] = level
	}
	if fast {
		v["service_tier"] = "priority"
		v["extraBody"] = map[string]any{"service_tier": "priority"}
	}
	return v
}

// openCodeReasons is whether a model of magpie's is marked reasoning in
// opencode.json, which OpenCode 1 shows as 支持推理 in its model tooltip
// and takes for a model that thinks (#725: OpenCode Zen's
// mimo-v2.6-flash-free, which thinks with no levels to pick, said 不支持推理
// through magpie where it says it reasons under OpenCode's own Zen). OpenCode
// 1 also adds low, medium and high of its own to the variants of a reasoning
// model (ProviderTransform.variants; checked with 1.18.34), so one with levels
// is marked only when it has those three, else it would be offered levels it
// doesn't have; one with none gets them as it does under OpenCode's own
// provider, and the gateway asks a model with a thinking switch alone no more
// than high (fitFor). OpenCode 2 doesn't read the flag.
func openCodeReasons(m catalog.Model) bool {
	if len(m.Efforts) == 0 {
		return m.Reasoning
	}
	for _, e := range []string{"low", "medium", "high"} {
		if !slices.Contains(m.Efforts, e) {
			return false
		}
	}
	return true
}

// orderedJSON is a JSON object that keeps its keys in the order given,
// where a map's would come out sorted.
type orderedJSON []jsonPair

type jsonPair struct {
	k string
	v any
}

func (o orderedJSON) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, p := range o {
		if i > 0 {
			b = append(b, ',')
		}
		k, err := json.Marshal(p.k)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(p.v)
		if err != nil {
			return nil, err
		}
		b = append(append(append(b, k...), ':'), v...)
	}
	return append(b, '}'), nil
}

// modelEffort is the model's own name for level, one of pi-ai's (none for
// its off): level itself when efforts name it, else the one of efforts
// that names it in a vendor's words (catalog.EffortAliases: Trae's light
// and extra_high, as Our Free Model's plugin lists them), "" when it takes
// none such. dsh and Pi offered only the levels named in pi-ai's words, so
// such a model's light, high and extra_high showed in dsh as high alone
// (nianshou5 on Discord). The name returned is what the agent sends, so
// the vendor gets the level in the words it listed.
func modelEffort(efforts []string, level string) string {
	if slices.Contains(efforts, level) {
		return level
	}
	for _, e := range efforts {
		if catalog.EffortLevel(e) == level {
			return e
		}
	}
	return ""
}

// piThinkingLevels is the thinkingLevelMap for a model's efforts: every one
// of Pi's levels (piLevels, pi-ai's EXTENDED_THINKING_LEVELS), the model's
// own mapped to its name for it (modelEffort) and the others null. Pi
// builds /thinking from the map (getSupportedThinkingLevels): a level set
// to null is hidden and skipped, while one left out is offered (all but
// xhigh and max), so a map
// naming only max had Pi offer minimal and medium too, which the vendor
// turned away (#243). Pi's off is the model's none when it takes one. A
// model without none has off hidden — Pi's off asks a Responses model for
// effort none and leaves a Chat model on the vendor's default thinking —
// except a Claude on Anthropic's Messages API (claudeOff), where Pi's off
// sends thinking disabled, which Claude takes whatever its levels; there
// off is left out, for Pi to offer as before. Another vendor's model there
// keeps off hidden: without none it always thinks, and ZCode's
// GLM-5.3-Flash turned Pi's off away ("该模型始终支持思考，不可关闭", #699),
// as a level left out is one Pi offers. A model whose levels magpie doesn't
// know gets no map: Pi's own defaults, as before.
func piThinkingLevels(efforts []string, claudeOff bool) map[string]any {
	if len(efforts) == 0 {
		return nil
	}
	levels := map[string]any{}
	for _, l := range piLevels {
		w := l
		if l == "off" {
			w = "none"
		}
		if e := modelEffort(efforts, w); e != "" {
			levels[l] = e
		} else {
			levels[l] = nil
		}
	}
	if levels["off"] == nil && claudeOff {
		delete(levels, "off")
	}
	return levels
}

// openCodeKeyAt is the key an OpenCode-shaped agent (id) sends the gateway
// at gw: the gateway's own, which OpenCode and MiMo Code are told apart by
// their User-Agents with, or for DevEco Code, parts of whose code still
// send OpenCode's User-Agent, one that names it.
func openCodeKeyAt(id, gw string) string {
	if id == "deveco" {
		return agentKeyAt(id, gw)
	}
	return keyAt(gw)
}

func pi(home string) *Agent { return piIn(here(home)) }

// piDir is Pi's agent folder at a place: PI_CODING_AGENT_DIR's when set,
// "~" in it standing for home, else ~/.pi/agent (config.js, getAgentDir).
// A relative one is Pi's working directory's, which magpie can't know, so
// it is not taken; nor this machine's variable for a WSL distro's Pi.
func piDir(at place) string {
	if at.spell == nil {
		if d := homeDir(at.home, appdir.Getenv("PI_CODING_AGENT_DIR")); d != "" {
			return d
		}
	}
	return at.join(".pi", "agent")
}

// homeDir is the folder an agent's variable names, "~" and "~/…" expanded
// to home as Pi does; "" when it is empty or relative.
func homeDir(home, d string) string {
	if d == "~" || strings.HasPrefix(d, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(d, `~\`)) {
		d = filepath.Join(home, d[1:])
	}
	if !filepath.IsAbs(d) {
		return ""
	}
	return filepath.Clean(d)
}

// beforeMagpie is a copy of an agent's own files taken before magpie first
// writes them (file.before-magpie beside each), which Disconnect puts back
// byte for byte when what it left says the same as the copy: the same
// JSON, in the user's own order, spacing and comments-free layout. Where
// they differ (the user changed something while connected), what
// Disconnect left stands. A file that wasn't there (named in the stash
// under absent) goes again when nothing but empty objects is left in it.
type beforeMagpie struct {
	absent string
	files  []string
}

// take copies each file aside, or notes it absent; a file that can't be
// read is neither, and isn't put back.
func (b beforeMagpie) take() {
	var gone []string
	for _, f := range b.files {
		raw, err := os.ReadFile(f)
		switch {
		case err == nil:
			if edit.WriteAtomic(f+".before-magpie", raw) != nil {
				os.Remove(f + ".before-magpie")
			}
		case errors.Is(err, fs.ErrNotExist):
			os.Remove(f + ".before-magpie")
			gone = append(gone, filepath.Base(f))
		default:
			os.Remove(f + ".before-magpie")
		}
	}
	stash(map[string]string{b.absent: strings.Join(gone, "\n")})
}

// restore puts back what take kept, where Disconnect left the same.
func (b beforeMagpie) restore() error {
	gone := strings.Split(unstash(b.absent), "\n")
	for _, f := range b.files {
		cur, err := os.ReadFile(f)
		if err != nil {
			os.Remove(f + ".before-magpie")
			continue
		}
		var now any
		if json.Unmarshal(edit.TrimBOM(cur), &now) != nil { // a BOM is the user's own (#1534)
			continue
		}
		if was, err := os.ReadFile(f + ".before-magpie"); err == nil {
			var then any
			if json.Unmarshal(edit.TrimBOM(was), &then) == nil && reflect.DeepEqual(now, then) && !bytes.Equal(cur, was) {
				if err := edit.WriteAtomic(f, was); err != nil {
					return err
				}
			}
			os.Remove(f + ".before-magpie")
			continue
		}
		if slices.Contains(gone, filepath.Base(f)) && emptyJSON(now) {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	return nil
}

// emptyJSON says v is an object holding nothing but empty objects.
func emptyJSON(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for _, x := range m {
		if !emptyJSON(x) {
			return false
		}
	}
	return true
}

// piIn configures Pi at this machine's home.
func piIn(at place) *Agent {
	const id, name = "pi", "Pi"
	dir, key := piDir(at), at.gwKey
	path := filepath.Join(dir, "settings.json")
	modelsPath := filepath.Join(dir, "models.json")
	auth := filepath.Join(dir, "auth.json")
	get := func(k string) (string, bool) { return edit.GetJSON(path, k) }
	set := func(kvs ...edit.KV) error { return edit.SetJSON(path, kvs...) }
	pair := pairSet(set, "defaultProvider", "defaultModel")
	// the model a new session starts on, as the model field shows it
	startup := func() string { return piStartup(path, pairGet(get, "defaultProvider", "defaultModel")()) }
	block := piBlockKept(modelsPath, func() any {
		b := magpieProviderJSONAt("pi", id, at.gw()).(map[string]any)
		// the protocol picked in its row (pi_protocol.go)
		if on := piProtocol(at); on != "" {
			b = piProviderOn(magpieModels(id), at.gw(), on)
		}
		b["apiKey"] = key()
		return b
	})
	// Pi's decision and image models for codemode (pi_extension.go).
	extension := func() error { return piExtensionSynced(dir, modelsPath, at.v1(), key()) }
	// the pi-magpie extension serves provider "magpie" live, so Pi's
	// models.json block is not written and magpie's own stale one goes
	// (pimagpie.go)
	viaExt := func() bool { return piMagpieInstalled(path) }
	writeMagpie := func() error {
		if viaExt() {
			if err := dropPiBlock(modelsPath, func() string {
				return wiringOff(name, modelsPath, func(k string) (string, bool) { return edit.GetJSON(modelsPath, "providers."+magpieID+"."+k) },
					"baseUrl", at.v1(), "apiKey", key())
			}); err != nil {
				return err
			}
			return extension()
		}
		if err := edit.SetJSON(modelsPath, edit.KV{Path: "providers." + magpieID, Value: block()}); err != nil {
			return err
		}
		return extension()
	}
	// the user's two files as they were before magpie's first write, put
	// back byte for byte by Disconnect where it leaves them saying the same
	before := beforeMagpie{at.key(id + ".before.absent"), []string{path, modelsPath}}
	// the entries of enabledModels a sync took out (scope_gone.go)
	gone := at.key(id + ".scope.gone")
	a := &Agent{
		Telemetry: piTelemetry(at, path),
		ID:        id, Name: name, Icon: id, Bin: id, Dir: dir, Path: path, Spelled: prefixed,
		UA:      []string{"pi-"},
		Restore: before.restore,
		Check: func() string {
			if p, _ := get("defaultProvider"); p != magpieID {
				return ""
			}
			if viaExt() {
				return ""
			}
			return wiringOff(name, modelsPath, func(k string) (string, bool) { return edit.GetJSON(modelsPath, "providers."+magpieID+"."+k) },
				"baseUrl", at.v1(), "apiKey", key())
		},
		ListOnly: true,
		Sync: func() error {
			if viaExt() {
				if err := writeMagpie(); err != nil { // drops the stale block
					return err
				}
			} else if err := syncJSON(modelsPath, "providers."+magpieID, block); err != nil {
				return err
			}
			if err := extension(); err != nil {
				return err
			}
			// an entry on a model magpie no longer gives Pi names nothing
			// (#2055, scope_gone.go)
			return piScopeSynced(path, modelsPath, gone)
		},
		// a provider renamed takes its magpie/<id>/ entries in enabledModels
		// with it: an entry left on the old id names nothing, and Pi would
		// leave that model out of Ctrl+P (#1919, #1828)
		RenameRefs: func(from, to string) (bool, error) {
			scopeGoneRename(gone, from, to)
			next, ok := renameRefList(piScope(path), from, to)
			if !ok {
				return false, nil
			}
			return true, edit.SetJSON(path, edit.KV{Path: "enabledModels", Value: next})
		},
		Fields: []Field{
			{
				Key: "model", Label: "model",
				// what a new session starts on, which enabledModels decides
				Get: startup,
				Set: func(v string) error {
					if v == "" {
						if err := edit.DelJSON(path, "defaultProvider", "defaultModel"); err != nil {
							return err
						}
						if err := edit.DelJSON(modelsPath, "providers."+magpieID); err != nil {
							return err
						}
						if err := extension(); err != nil {
							return err
						}
						forget(gone)
						return piScopeWithout(path)
					}
					if ref, ok := strings.CutPrefix(v, magpieID+"/"); ok && isMagpie(ref) {
						if _, has := edit.GetJSON(modelsPath, "providers."+magpieID); !has {
							if p, _ := get("defaultProvider"); p != magpieID {
								before.take()
							}
						}
						if err := writeMagpie(); err != nil {
							return err
						}
					}
					if err := pair(v); err != nil {
						return err
					}
					// a model outside the user's Ctrl+P list would never start
					return piScopeWith(path, v)
				},
				Options: func(cur map[string]string) []Option {
					return withVia(ownOptionsFrom(piRegistry(id), auth, cur["model"]), id, magpieID+"/")
				},
			},
			{
				// Pi's startup thinking level, the same list its /thinking offers;
				// Pi clamps it to what the model supports. Only this field is
				// written, and only when it changed: rebuilding providers.magpie
				// here replaced model fields a person had edited, such as a
				// contextWindow. Picking the model, and the catalog sync, still
				// refresh the provider.
				//
				// For a model of magpie's, the levels are those Pi offers for
				// it, from the entry magpie writes, and a level it doesn't
				// offer is shown as the one Pi runs it at: magpie showed max
				// for a group Pi offered off alone for, so ran without
				// reasoning (#597).
				Key: "effort", Label: "thinking",
				Get: func() string {
					v, _ := get("defaultThinkingLevel")
					if offered := piOffered(id, startup()); v != "" && offered != nil {
						return piClamp(v, offered)
					}
					return v
				},
				Set: func(v string) error {
					cur, _ := get("defaultThinkingLevel")
					if v == cur {
						return nil
					}
					if v == "" {
						return edit.DelJSON(path, "defaultThinkingLevel")
					}
					return set(edit.KV{Path: "defaultThinkingLevel", Value: v})
				},
				Options: func(cur map[string]string) []Option {
					if offered := piOffered(id, cur["model"]); offered != nil {
						return static(offered...)
					}
					return static(piLevels...)
				},
			},
		},
	}
	// the protocol it asks magpie's models on (pi_protocol.go)
	a.Fields = append(a.Fields, piProtocolField(at, modelsPath, writeMagpie, viaExt))
	return a
}

// readOwnAuth is os.ReadFile for an agent's own sign-ins (OpenCode's
// auth.json and its kin), left unread with account discovery off (#1535).
func readOwnAuth(path string) ([]byte, error) {
	if settings.AccountDiscoveryOff() {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(path)
}
