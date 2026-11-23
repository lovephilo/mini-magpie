# mini-magpie Architecture Roadmap & Compatibility Contract

This document records mini-magpie's long-term architectural direction, the
non-negotiable compatibility boundaries for the official Magpie plugin
ecosystem, and the phased refactoring plan.

## Strategic Direction

1. **Zero capability reduction**: Preserve every existing capability in
   mini-magpie (gateway protocols, routing/fallback, Pi wiring, ChatGPT/codex
   built-in provider, custom & remote endpoints, external plugin ecosystem,
   Library/MCP/Skill router, Sessions, Memory/distillation, Usage/billing,
   Masking/PII, Backup/WebDAV sync, Browser tools, Media routes, TUI, Web/GUI).
2. **Independent long-term maintenance**: Diverge cleanly from upstream
   `yetone/magpie` rather than preserving upstream merge compatibility at the
   expense of internal modularity.
3. **Full compatibility with the official Magpie plugin ecosystem**: Any
   community or third-party plugin targeting Magpie's public plugin contracts
   (`magpie-community/plugins`, npm packages, local modules) must continue to
   install, load, and run without modification.

## Official Plugin Ecosystem Compatibility Contract

Every refactor across all phases MUST treat the following six boundaries as
hard compatibility invariants:

1. **Registry & Distribution (`@magpie-community/*`)**
   - Keep `MarketURL` (`https://raw.githubusercontent.com/magpie-community/plugins/main/registry.json`)
     and `distBase` (`https://raw.githubusercontent.com/magpie-community/plugins/dist`)
     in [`internal/plugin/market.go`](../internal/plugin/market.go) and
     [`internal/plugin/dist.go`](../internal/plugin/dist.go).
   - Keep read-only plugin metadata acceleration caches (tagged catalog,
     README cache, and popularity counts) with GitHub raw / npm fallbacks in
     [`internal/plugin/catalog.go`](../internal/plugin/catalog.go),
     [`internal/plugin/readme_cache.go`](../internal/plugin/readme_cache.go),
     and [`internal/stats/plugins.go`](../internal/stats/plugins.go).
   - Keep `package.json` `magpie.*` discovery fields (`magpie.agent`,
     `magpie.middleware`, `magpie.gateway`, `magpie.options`, `magpie.icon`,
     `magpie.name`, `magpie.summary`, etc.) and Bun/npm host installation.

2. **Provider Plugin Host & Gateway Transport**
   - Preserve [`internal/plugin/host.js`](../internal/plugin/host.js),
     [`internal/plugin/pi.js`](../internal/plugin/pi.js), and the stdio
     JSON-RPC protocol in [`internal/plugin/host.go`](../internal/plugin/host.go)
     (`input.magpie.*`, `usage.magpie_deferred`, nullable `UsageWindow.Used` /
     `Balance`, plugin options, daily check-in, and async request hooks).
   - Preserve gateway-side plugin compatibility routes and envelopes:
     `GET /v1/magpie/accounts`, `X-Magpie-Account`, Gemini Code Assist
     envelopes in [`internal/gateway/codeassist.go`](../internal/gateway/codeassist.go),
     and `/v1/models?format=opencode` / `opencode2`.

3. **Agent Plugin Runtime (`moejs`)**
   - Preserve [`internal/agentplug/agentplug.go`](../internal/agentplug/agentplug.go)
     exports and semantics (`agent`, `connect`, `own`, `startup`, `library`,
     `launch`, `merge`, `effort`, `aliases`).

4. **Gateway Extension Points (P3 / P4)**
   - Preserve JS middleware hooks (`onRequest`, `onProvider`, `onAccount`,
     `onEvent`, `onResponse`, `strategies`, `onUsage`) in
     [`internal/middleware`](../internal/middleware) and [`internal/gwmw`](../internal/gwmw).
   - Preserve OpenCode/community plugin MCP tools at `/mcp/magpie/tools`
     ([`internal/gwtool`](../internal/gwtool), [`internal/plugin/tools.go`](../internal/plugin/tools.go)),
     routing strategies ([`internal/routes`](../internal/routes)),
     observers, and budget hooks ([`internal/gwbudget`](../internal/gwbudget)).

5. **Window UI Plugin Kernel (P1 / P5 / P6)**
   - Treat `window.magpie` (`pluginrt.API = "1.0"`, `magpie.plugin`,
     `magpie.strings`, `magpie.ui`, page/panel/menu slots) in
     [`internal/gui/assets/kernel.js`](../internal/gui/assets/kernel.js) and
     [`internal/gui/assets/pluginpages.js`](../internal/gui/assets/pluginpages.js)
     as a frozen, backward-compatible public SDK for community pages, panels,
     and row menu items.

6. **External Protocol & Metadata Identifiers**
   - Never rename external wire/config namespaces when decoupling the Go
     repository identity: keep `package.json` `"magpie"` keys, `X-Magpie-*`
     headers, `MAGPIE_*` environment variables, `/v1/magpie/*` & `/mcp/magpie/*`
     paths, `pluginrt.API = "1.0"`, and MCP metadata keys such as
     `usemagpie.ai/pending` and `usemagpie.ai/files` in
     [`internal/gateway/image_mcp.go`](../internal/gateway/image_mcp.go).

---

## ADR-001: Fork Decoupling Boundaries

- **Status**: Accepted (2026-11-23)
- **Context**: mini-magpie is an independently maintained hard fork of
  `yetone/magpie`. Prior to this decision, the repository still declared module
  `github.com/yetone/magpie`, pointed its updater at `usemagpie.ai` /
  `yetone/magpie-releases`, retained upstream PostHog telemetry code, and relied
  on a `mini-` version prefix in `Makefile` to prevent unintended upstream
  updates and telemetry uploads.
- **Decisions**:
  1. **Go module path**: Migrate `go.mod` and Go imports from
     `github.com/yetone/magpie` to `github.com/lovephilo/mini-magpie`. External
     wire/plugin identifiers remain unchanged per the contract above.
  2. **Updater (`internal/update`)**: Point update checks and release downloads
     at `lovephilo/mini-magpie` GitHub Releases (aligned with
     [`.github/workflows/release.yml`](../.github/workflows/release.yml)),
     removing upstream `usemagpie.ai` feed and upstream signing-key coupling.
  3. **Telemetry & plugin market network (`internal/stats`)**: Remove PostHog
     telemetry, hardcoded upstream PostHog key, and all background/write
     reporting (`Send`, `Run`, `sendPlugins`, `Like`). Retain read-only
     official plugin metadata acceleration and Discover popularity stats
     (`GET /api/plugins/stats`, tagged catalog, README cache) with GitHub raw
     and npm fallbacks.
- **Consequences**:
  - Clean repository identity with zero accidental calls to upstream telemetry
    or upstream release channels, even on plain `go build` without `Makefile`.
  - Official community plugin discovery and installation continue to work
    identically to upstream.
  - Note: PII runtime model download URLs in `internal/pii/pii.go` remain
    explicitly documented until mirrored under `lovephilo/mini-magpie` releases
    so local PII masking capability is not broken.

---

## Phased Architectural Evolution Plan

### Phase 0: Independent Identity & Post-Fork Hygiene
- **0.1 Docs & CI hygiene**: Land this roadmap/ADR, fix broken README icons,
  clean stale `site/public` references, update issue links, and ensure CI runs
  on both `main` and `master`.
- **0.2 Go module migration**: Rename `github.com/yetone/magpie` to
  `github.com/lovephilo/mini-magpie` across `go.mod`, Go imports, `Makefile`,
  `build/pkg-shards.sh`, `internal/proc/listener.go`, `internal/gateway/held_report.go`,
  and `internal/otlp/otel_wire.go` (preserving external PII asset URLs and
  plugin wire contracts).
- **0.3 Remove PostHog & write telemetry**: Strip PostHog client, daily
  reporting loops, write-side plugin reports/likes, and obsolete telemetry
  privacy toggles while keeping read-only Discover stats (`stats.PluginCounts`).
- **0.4 Switch updater & repo links to `lovephilo/mini-magpie`**: Retarget
  `internal/update` to `lovephilo/mini-magpie` GitHub Releases matching
  `release.yml` artifact naming, and update GUI/CLI repository & issue links.
- **0.5 Prune verified dead post-fork code**: Remove unused fields on
  `agent.Agent` (never assigned by Pi or `agentplug`), orphaned global hooks
  whose writers were deleted in `d92e26b`, and retired frontend fragments such
  as `ompadvisor.js`.

### Phase 1: Decompose the `Settings` Configuration Hub
- Split the 212-field flat `internal/settings.Settings` struct into cohesive
  domain structs embedded anonymously so on-disk `settings.json`, backups, and
  WebDAV sync remain 100% JSON byte-compatible.
- Expose narrow read views to consumers to reduce the 34-package fan-in.
- Replace manual field carry-over in `POST /api/settings` with explicit merge
  patch semantics while keeping `internal/gui/settings_keep_test.go` green.

### Phase 2: Replace Global Mutable Hooks with Explicit Dependency Injection
- Eliminate the 44 exported package-level mutable `func` variables wired via
  `init()` in three incremental batches:
  - **2A**: Infrastructure packages (`netproxy`, `settings`, `catalog`, `edit`).
  - **2B**: `provider` <-> `gateway` / `usage` / `access` narrow port interfaces.
  - **2C**: Introduce a single composition root (`internal/app`) wiring
    `gateway.Server`, `gui.App`, `cli`, and `tui` via explicit `Deps`.
- Add a static AST guard test forbidding new exported mutable package-level
  `func` hooks under `internal/`.

### Phase 3: Decompose God Packages (`internal/gateway` & `internal/provider`)
- Split `internal/gateway` (~118k LOC) into cohesive internal subpackages
  without changing any HTTP/WS/SSE contract:
  1. `internal/gateway/protocol` (Chat/Responses/Anthropic/Gemini/IR codecs)
  2. `internal/gateway/media` (draw/video/speech/audio/embedding/rerank)
  3. `internal/gateway/tools` (search/browser/MCP/image MCP)
  4. `internal/gateway/codex` (isolate the 28 `codex_*.go` files behind a clean backend port)
  5. `internal/gateway/routing` (fallback/affinity/decide/rules/rate-limits)
  6. `internal/gateway/observability` (trace/conversations/archive/masking)
- Split `internal/provider` (~65k LOC) into `store`, `quota`, `codex`, and
  `group` subpackages.

### Phase 4: Real Vertical Slices for Standalone Built-in Plugins
- Move genuinely self-contained peripheral capabilities (`otel`, `redact`,
  `budget`, `search`, `warmups`) from thin `plugins/*` registration wrappers
  into cohesive feature slices, while keeping tightly coordinated core domains
  as clean internal subpackages (avoiding unnecessary abstraction).

### Phase 5: Progressive Frontend Modularization (Zero Framework Rewrite)
- Continue migrating remaining pages (`providers`, `agents`, `settings`,
  `plugins`, `panel`) and their `i18n` shards out of `app.js` / `i18n.js`
  using the existing `kernel.js` + `i18n-keys.test.cjs` architecture.
- Consolidate private core globals behind an internal core namespace while
  keeping the public `window.magpie` plugin SDK (P1/P5/P6) strictly compatible.
- Audit and clean legacy Playwright test files targeting removed built-in
  agents while preserving all shared gateway/UI regression coverage.
