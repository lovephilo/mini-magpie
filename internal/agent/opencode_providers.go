package agent

import (
	"maps"
	"slices"
)

// openCodeNative is magpie's provider block for an OpenCode config, in
// OpenCode 1's words (magpieProviderJSONAt's "opencode" shape), as OpenCode
// 2 reads it from provider (packages/core/src/v1/config/migrate.ts,
// migrateStandardProvider and migrateModel; checked against what 2.1.4's
// opencode debug config makes of it): npm is package "aisdk:<npm>",
// options (magpie's baseURL and apiKey) are settings, a model's modalities
// are capabilities beside tools (true, OpenCode's default), and its
// variants a list of {id, settings, body} (openCodeNativeVariant).
// reasoning, which OpenCode 2 doesn't read, goes.
func openCodeNative(block any) any {
	b, _ := block.(map[string]any)
	out := map[string]any{"name": b["name"]}
	if npm, _ := b["npm"].(string); npm != "" {
		out["package"] = "aisdk:" + npm
	}
	if o, ok := b["options"]; ok {
		// setCacheKey is no setting of the package's but OpenCode 2's
		// supportsPromptCacheKey, for the whole provider (migrate.ts,
		// migrateStandardProvider; #5468)
		if om, ok := o.(map[string]any); ok {
			if ck, has := om["setCacheKey"]; has {
				out["compatibility"] = map[string]any{"supportsPromptCacheKey": ck}
				om = maps.Clone(om)
				delete(om, "setCacheKey")
				o = om
			}
		}
		out["settings"] = o
	}
	// in the order magpie lists them (#4575): OpenCode lists a provider's
	// models in the catalog's order.
	in, listed := b["models"].(orderedJSON)
	if !listed {
		return out
	}
	ms := orderedJSON{}
	for _, p := range in {
		m, _ := p.v.(map[string]any)
		e := map[string]any{"name": m["name"]}
		if mod, ok := m["modalities"].(map[string]any); ok {
			e["capabilities"] = map[string]any{"tools": true, "input": mod["input"], "output": mod["output"]}
		}
		if l, ok := m["limit"]; ok {
			e["limit"] = l
		}
		// a cost is a list of tiers in OpenCode 2, its cache prices
		// under cache (migrateModel's costs)
		if c, ok := m["cost"].(map[string]any); ok {
			e["cost"] = []any{map[string]any{"input": c["input"], "output": c["output"],
				"cache": map[string]any{"read": c["cache_read"], "write": c["cache_write"]}}}
		}
		if vs, ok := m["variants"].(orderedJSON); ok {
			list := []any{}
			for _, p := range vs {
				list = append(list, openCodeNativeVariant(p.k, p.v))
			}
			e["variants"] = list
		}
		ms = append(ms, jsonPair{p.k, e})
	}
	out["models"] = ms
	return out
}

// openCodeSettings are the options of an @ai-sdk/openai-compatible model
// that OpenCode 2 reads itself; any other a variant has goes in the
// request's body as it is (packages/core/src/v1/config/provider-options.ts,
// COMPATIBLE_KEYS).
var openCodeSettings = []string{"apiKey", "baseURL", "headers", "body", "extraBody", "timeout",
	"chunkTimeout", "headerTimeout", "disabled", "reasoningEffort", "textVerbosity", "user", "strictJsonSchema"}

// openCodeNativeVariant is the variant named id, opts its options in
// OpenCode 1's words, as OpenCode 2 has it: the options it reads itself in
// settings, the rest in body, there only when there are some (a fast
// variant's service_tier, beside its extraBody).
func openCodeNativeVariant(id string, opts any) orderedJSON {
	o, _ := opts.(map[string]any)
	settings, body := map[string]any{}, map[string]any{}
	for k, v := range o {
		if slices.Contains(openCodeSettings, k) {
			settings[k] = v
		} else {
			body[k] = v
		}
	}
	out := orderedJSON{{"id", id}, {"settings", settings}}
	if len(body) > 0 {
		out = append(out, jsonPair{"body", body})
	}
	return out
}
