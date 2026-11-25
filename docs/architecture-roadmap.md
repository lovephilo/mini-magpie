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
     envelopes in [`internal/gateway/protocol/codeassist.go`](../internal/gateway/protocol/codeassist.go),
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

## ADR-002: Flat `Settings` Struct with Domain-File Decomposition & Allowlisted Merge-Patch

- **Status**: Accepted (2026-11-24)
- **Context**: Phase 1 originally proposed splitting `internal/settings.Settings`
  into anonymously embedded domain sub-structs. A codebase-wide audit found:
  1. Go forbids promoted fields in composite struct literals (`Settings{Theme: "dark"}`),
     which would break **495 non-empty `Settings{...}` literals across 195 test files**
     and force every future developer and coding agent to memorize which embedded
     sub-struct owns each field.
  2. Embedding sub-structs inside `package settings` does **not** reduce package
     import fan-in (all 33 importing packages still import `internal/settings`),
     whereas 3 packages (`browserext`, `mcpauth`, `oidc`) imported all of
     `internal/settings` solely for `settings.Dir()` (a 1-line wrapper around
     `appdir.Config()`).
  3. The real change-amplification trap was `settingsapi.Merge`, which decoded
     into a zero-value `Settings` and manually carried over ~160 fields, plus the
     3,098-line `internal/settings/settings.go` god file mixing schema, storage,
     per-model logic, sync ownership, mutators, normalization, and usage clears.
- **Decision**:
  1. Keep `settings.Settings` as a **flat Go struct** (preserving 100% JSON
     byte-compatibility and idiomatic Go composite-literal DX/AX).
  2. Decompose `internal/settings/settings.go` into cohesive domain files
     (`settings.go`, `store.go`, `models.go`, `mutators.go`, `normalize.go`,
     `usage.go`, `keepown.go`, alongside existing `allowips.go`, `bark.go`,
     `clone.go`, `masking.go`, `name.go`, `origins.go`, `otel.go`, `proxies.go`,
     `sameas.go`).
  3. Replace manual carry-over in `internal/settingsapi.Merge` with allowlisted
     **Clone-and-Patch** over `cur.Clone()` using `settingsapi.Keys` as the single
     source of truth (decoding each present allowlisted key into a fresh zero
     value so nested structs/maps replace cleanly).
  4. Trim `Dir()`-only imports of `internal/settings` to `appdir.Config()`, and
     defer consumer-side decoupling of actual config reads to Phase 2's narrow
     port interfaces (avoiding duplicate field-copying view structs).
- **Consequences**:
  - Eliminates ~240 lines of manual carry-over boilerplate and makes silent
    settings-wiping on `POST /api/settings` structurally impossible for new fields.
  - Zero test literal churn across 195 test files; zero risk of field-move
    breakage across sub-struct boundaries.
  - Reduces `internal/settings` non-test import fan-in from 33 to 30 packages,
    with deeper decoupling arriving naturally via Phase 2 port interfaces.

---

## Phased Architectural Evolution Plan

### Phase 0: Independent Identity & Post-Fork Hygiene *(Completed)*
- **0.1 Docs & CI hygiene**: Landed this roadmap/ADR (`d8f7152f`), fixed broken
  README icons, cleaned stale `site/public` references, removed upstream
  partner presets (`afc311d1`), and ensured CI runs on `main` and `master`.
- **0.2 Go module migration**: Renamed `github.com/yetone/magpie` to
  `github.com/lovephilo/mini-magpie` across the repository (`9aab7e82`).
- **0.3 Remove PostHog & write telemetry**: Stripped PostHog client, write
  reporting/likes, and obsolete privacy toggles while preserving read-only
  Discover stats (`e0eebf02`).
- **0.4 Switch updater & repo links to `lovephilo/mini-magpie`**: Retargeted
  `internal/update`, release notes, and repo links (`14dc26d8`).
- **0.5 Prune verified dead post-fork code**: Removed orphaned global hooks
  (`3d81551e`), 34 unused `agent.Agent` fields and dead wiring helpers
  (`b7c9f0ac`), and retired `ompadvisor.js`/`kimisub.js` frontend modules
  (`986b4194`).

### Phase 1: Decompose the `Settings` Configuration Hub *(Completed — see ADR-002)*
- Replaced manual field carry-over in `POST /api/settings` (`settingsapi.Merge`)
  with allowlisted Clone-and-Patch over `Settings.Clone()` using `settingsapi.Keys`
  as the single source of truth (`cc7d950c`), keeping `settings_keep_test.go`
  and `TestKeysAreWhatTheSaveWrites` green.
- Decomposed the 3,098-line `internal/settings/settings.go` into cohesive
  domain files (`settings.go`, `store.go`, `models.go`, `mutators.go`,
  `normalize.go`, `usage.go`, `keepown.go`) while preserving flat struct DX/AX
  and 100% JSON compatibility (`2b864bef`).
- Removed `Dir()`-only imports of `internal/settings` in `browserext`,
  `mcpauth`, and `oidc` in favor of `appdir.Config()` (`2b864bef`).

---

## ADR-003: Concurrency-Safe `hook.Slot[F]` Ports & AST Guard for Cross-Package Callbacks

- **Status**: Accepted (2026-11-24)
- **Context**: mini-magpie had 44 exported package-level mutable `func` globals
  (6 dead post-fork hooks removed in Phase 0.5, 38 active cross-package hooks).
  Raw mutable `var Foo func(...)` globals suffered from three real issues:
  1. Unsynchronized reads on hot HTTP/background goroutines racing against
     writes at startup or in tests.
  2. Manual `was := pkg.Foo; pkg.Foo = ...; t.Cleanup(...)` boilerplate across
     dozens of tests, several of which leaked state by resetting to `nil`
     instead of restoring the previous value.
  3. Moving all `init()` wiring out of mid-layer packages (`usage`, `netproxy`,
     `library`, `gateway`) into a top-level `internal/app` composition root
     would break mid-layer unit/integration tests (`internal/gateway`,
     `internal/provider`, `internal/library`) that cannot import a top-level
     `internal/app` without introducing import cycles.
- **Decision**:
  1. Introduce a zero-dependency generic atomic slot `internal/hook.Slot[F]`
     with lock-free `Get()`/`IsSet()` reads and `Set(fn) (restore func())` /
     `Snapshot() (restore func())` writers.
  2. Replace all **38** active cross-package exported mutable `func` globals
     across `settings`, `netproxy`, `edit`, `catalog`, `provider`, `codexcat`,
     `plugin`, `probelog`, `access`, `mcpauth`, `memory`, `gateway`, `agent`,
     `usage`, `usageapi`, `library`, and `gui` with encapsulated atomic `Set*`
     setters (preserving package-level `init()` self-registration where
     mid-layer tests rely on linked-in collaborators, while keeping top-level
     entrypoints wired in `internal/cli` and `internal/gui`).
  3. Add a repository-wide AST guard test
     (`internal/hook/no_mutable_func_globals_test.go`) forbidding any new
     exported mutable package-level `func` globals under `internal/` or
     `plugins/` (only 11 documented default-implemented test seams such as
     clocks and paths remain allowlisted).
- **Consequences**:
  - Eliminates all 38 unsynchronized exported `func` globals and manual
    save/restore test leaks with zero import-cycle churn.
  - Any future contributor or agent attempting to add a new exported mutable
    `func` global hits an immediate CI failure directing them to `hook.Slot[F]`.

---

## ADR-004: Bottom-Up Subpackage Decomposition with Zero-Cost Parent Bridges

- **Status**: Accepted (2026-11-24)
- **Context**: `internal/gateway` (~118k LOC) and `internal/provider` (~65k LOC)
  combined core transport/wire primitives, protocol codecs, routing rules,
  persistence, and HTTP/SSE orchestration inside two flat Go packages. Moving
  large mid-layer slices (such as `ir.go` + all four codecs, or `codex_*`) in
  a single rewrite would risk wide regressions, churn across hundreds of
  integration tests, and broken `git blame`.
- **Decision**:
  1. Decompose bottom-up along strict one-way dependency layers: extract
     leaf foundations first (`wirejson`, `stream`, `archive`, `protocol`
     primitives under `internal/gateway`; `rules` and `quotahist` under
     `internal/provider`) so higher-level codecs and domain slices can import
     them cleanly with zero import cycles.
  2. Always relocate source files via `git mv` to preserve `git blame` and
     commit history.
  3. Keep thin zero-cost Go type aliases (`type X = subpkg.X`) and forwarding
     wrappers in a single bridge file per subpackage inside the parent package
     (e.g. `internal/gateway/wirejson.go`, `stream.go`, `archive.go`,
     `protocol.go`; `internal/provider/rules.go`, `quotahist.go`), preserving
     100% API compatibility for `cli`, `gui`, `tui`, `davsync`, and existing
     integration tests while new subpackages import the leaf packages directly.
  4. Replace unsynchronized package-level test knobs encountered during
     extraction (`bodyStall`, `foldCase`/`ruleHome`, `bucketCap`,
     `archiveFirstPrune`, `readQuotaHist`) with concurrency-safe atomic or
     `hook.Slot` setters returning restore closures.
- **Consequences**:
  - Each extracted subpackage compiles and runs fast isolated unit tests
    (<2s under `-race`) without booting `gateway.Server` or `provider` stores.
  - Parent packages shrink monotonically with zero behavioral regressions and
    minimal call-site churn.

---

### Phase 2: Replace Global Mutable Hooks with Explicit Port Slots *(Completed — see ADR-003)*
- **2A** (`00435b75`): Replaced the 6 infrastructure mutable `func` globals
  (`settings.SSHAddress`, `netproxy.HTTP1`, `edit.Mark`, `catalog.UserSame`,
  `catalog.Forget`, `catalog.Changed`) with atomic setters and restore helpers.
- **2B** (`1acdb5fa`): Introduced `internal/hook.Slot[F]` and replaced 18
  mid-layer mutable `func` globals across `provider`, `codexcat`, `plugin`,
  `probelog`, `access`, `mcpauth`, and `memory`.
- **2C** (`bb8e4303`): Replaced the final 14 upper-layer mutable `func` globals
  across `gateway`, `agent`, `usage`, `usageapi`, `library`, and `gui`, and
  added the repository-wide static AST guard test
  `internal/hook/no_mutable_func_globals_test.go`.

### Phase 3: Decompose God Packages (`internal/gateway` & `internal/provider`) *(In Progress — see ADR-004)*
- **Completed Wave 1 foundations (6 subpackages, ~8.4k prod LOC extracted)**:
  - **3A-1** (`4b1b8425`): `internal/gateway/wirejson` — fast JSON scanner,
    partial decoder, UTF-8/surrogate sanitizer (`TextBody`), held-body memo
    cache, and JSON Schema type inference engine.
  - **3A-2** (`d5568cfe`): `internal/gateway/stream` — SSE reader/writer,
    bare upstream error framing, HTTP/2 upload `StallGuard` with atomic
    `BodyStall`/`SetBodyStall`, per-try `TryNet`/`NetTrace`, and
    protocol-aware `ContentCounter`.
  - **3A-3** (`23200fe5`): `internal/gateway/archive` — bounded/unlimited
    temporary-file `Spool`, disk/bucket archive storage & retention pruning,
    and masked wire-header diagnostics (`HeaderLog`, `CallHeaders`,
    `UpstreamHeaders`).
  - **3A-4** (`6ae7ec7b`): `internal/gateway/protocol` — cross-API
    structured-output `Format` translation, whole-reply-to-SSE conversion,
    offsetless citation filtering, and Gemini tool schema shaping.
  - **3B-1** (`fbbc1482`): `internal/provider/rules` — group routing rule
    DSL parser/formatter, `TimeWindow`, `Cond` evaluator, and cross-platform
    Unix/Windows/WSL `FolderUnder` matcher.
  - **3B-2 / 3B-3** (`d8e73107`, `2d42b2fe`): `internal/provider/quotahist` —
    all three persisted time-series stores (`quota-history.json`,
    `balance-history.json`, `credits-daily.json`), low-allocation custom JSON
    serializer, balance burn-rate projection, and `BalanceNumber`.
- **Completed Wave 2–4 domain extractions (14 subpackages total, ~44.9k prod LOC extracted across `internal/gateway` & `internal/provider`)**:
  - **Gateway stream & wirejson expansion** (`42603a2d`, `f75078d3`):
    `internal/gateway/stream` (7 files, 2.2k LOC, including `loop_guard.go`
    and `ttft.go`) and `internal/gateway/wirejson` (6 files, 2.8k LOC,
    including JSON body mutators).
  - **Gateway media** (`887e4fea`): `internal/gateway/media` (7 files, 1.9k
    LOC) — base64/image input shaping, HEIC/WebP conversion, image detail &
    retention, and Codex image helpers.
  - **Gateway protocol IR, codecs, and wire shapers** (`482cd0e9`,
    `8aa492e6`, `b1a2c639`, `f75078d3`, `d016fd71`, `633322bd`, `f18b31f4`):
    `internal/gateway/protocol` (61 files, 22.7k LOC) — canonical IR, usage
    wire codecs, all five protocol codecs (`anthropic`, `chat`, `codeassist`,
    `gemini`, `responses`), codec-adjacent helpers (`chattidy`,
    `gemini_signature`, `responses_namespace`, `toolsearch`, `video_input`,
    etc.), text-call parsers, effort/quiet/image-tool/token-floor wire
    shapers, and error/refusal classifiers.
  - **Gateway codex** (`81ffa16a`): `internal/gateway/codex` (9 files, 2.1k
    LOC) — Responses WebSocket transport & delta keep-alive pool with
    injectable `SocketAccounting`, compaction failure guard, ChatGPT
    image/chat rate-limit & credit tracking (`hook.Slot` test overrides),
    Envoy 503/507 drop framing, tool-name reverse mapping, usage-limit reply
    passthrough, and per-account turn-state cache.
  - **Gateway tools** (`fecd1efc`): `internal/gateway/tools` (7 files, 1.4k
    LOC) — unified and legacy Magpie Browser MCP schemas & action unfolding,
    web_search scope & multi-key rotation/backoff pool, native search
    tallying, Streamable HTTP `MCPExchange`/`AskClient`, and gateway-key MCP
    access guard & JSON/SSE `tools/list` filter.
  - **Gateway routing** (`ad39eec9`, `74e2eaff`): `internal/gateway/routing`
    (14 files, 1.7k LOC) — wall-clock deadlines, Retry-After capping, remote
    auth-fail throttle, key/group routing helpers, side-request deadlines,
    careful cap refresh, offline detection, per-account effort/tier
    eligibility, persisted limit notices, disabled-model refusals, gateway
    key alias rewriting, Codex session parent metadata, and service-tier
    recording.
  - **Gateway observability** (`4b94c7de`): `internal/gateway/observability`
    (6 files, 1.2k LOC) — live token-rate learning, per-session speed
    curves, recent candidate speed decay, request-log shaping, cross-pod
    serving-lock coordination, and agent turn-done tracking (`ToolScan` /
    `Turns`) with atomic/`hook.Slot` test overrides.
  - **Gateway transport** (`0486ff8c`): `internal/gateway/transport` (9
    files, 2.2k LOC) — peer locality (`Local`/`Proxied`/`ViaPagePort`),
    caller API-key extraction, IP allowlist (`AllowGuard`), client IP
    extraction/scrubbing, CORS guard, HTTPS/TLS/mTLS listeners & certificate
    lifecycle, port-holder diagnostics, and the upstream HTTP transport
    stack (`DrawsApart`/`Replayable`/`RegionFresh`) with `hook.Slot` test
    overrides.
  - **Provider codexwire** (`a034ff13`): `internal/provider/codexwire` (5
    files, 1.4k LOC) — ChatGPT Codex request shaping, tool-name/strict
    sanitization, zstd framing, and sent-body inspection.
  - **Provider icon** (`6d3b6b9b`): `internal/provider/icon` (4 files, 1.1k
    LOC) — content-addressed icon storage, SSRF-guarded HTTP fetching via
    `iconproxy`, site/panel favicon discovery, 256px PNG thumbnail cache, and
    plugin/market/repo icon resolution with `hook.Slot` test overrides.
  - **Provider balance** (`e8b73e01`): `internal/provider/balance` (7 files,
    2.1k LOC) — balance path expression parser/evaluator, manual `OwnBalance` /
    `Expiring` / `Refill` spend simulation with `hook.Slot` test overrides,
    `SpendCap` windowing, persisted wallet-spend & key-rate tracking, shared
    balance detection, and relay endpoint probing.
  - **Provider codex**: `internal/provider/codex` (10 files, 2.4k LOC) —
    Codex credential store & macOS keychain cache/prompt coordination,
    removed-home aside & permanent refresh-refusal records, Codex service-tier /
    client / compact / suggestions / review-free / credits settings policies,
    usage failure copy, rate-limit reset credits & usage ledger, and weekly +
    expiring auto-reset engines.
- **Remaining Phase 3 extractions**:
  - `internal/gateway`:
    1. Grow `internal/gateway/media` (draw/video/speech/audio/embedding/rerank)
       and `internal/gateway/codex` (remaining `*Server`-coupled `codex_*.go`
       behind a clean backend port).
    2. Grow `internal/gateway/routing` (fallback/affinity/decide/rules/rate-limits)
       and `internal/gateway/observability` (trace/conversations/history/live/masking beside `archive`).
  - `internal/provider`:
    - Continue splitting `store`, remaining `codex` OAuth/usage/quota helpers,
      `group`, and `quota` alerts/refresh orchestration.

### Phase 4: Real Vertical Slices for Standalone Built-in Plugins (Completed)
- Moved genuinely self-contained peripheral capabilities from thin `plugins/*`
  registration wrappers into cohesive feature slices while keeping core
  packages decoupled from plugins (`TestPluginsImportOnlyCore`):
  - **`plugins/otel`**: Absorbed the entire `internal/otlp` OTLP/HTTP exporter,
    resource attributes, wire serialization, and session transcript shipping
    (removing `internal/otlp`).
  - **`plugins/redact`**: Absorbed `Masker` (`gwmw.Masker` + `gwmw.Teller`),
    preview execution, and PII integration out of `internal/masking`, leaving
    `internal/masking` as a minimal config/preview extension-point package.
  - **`plugins/budget`**: Owns the `gwbudget.Limiter` + `gwbudget.Spender`
    adapter (`plugins/budget/limiter.go`), decoupling `internal/budget` from
    `internal/gwbudget`; added `gwbudget.Refusal.Scoped()` to remove concrete
    type assertions in `internal/gateway` and routed `chatpage` `read_url` and
    `web_fetch` reservations through `gwbudget`.
  - **`plugins/search`**: Owns the 8 built-in external search API drivers and
    response normalizers (`plugins/search/engines.go`) registered via the new
    `gwtool.ServeSearchAPI` / `gwtool.SearchAPI` port.
  - **`plugins/warmups`**: Owns serving-time scheduling of Codex window
    warm-ups and plugin daily check-ins via the dynamic `provider.ServeWarmups`
    / `provider.RunWarmups` lifecycle gate instead of unconditional background
    goroutines in `internal/gateway`.

### Phase 5: Progressive Frontend Modularization (Completed — Zero Framework Rewrite)
- Split the `internal/gui/assets/app.js` monolith into the core shell plus
  focused `pages/*.js` feature modules (`shell`, `picker`, `agents`,
  `providers`, `provider-editor`, `panel-quotas`, `plugins`, `settings`) while
  preserving zero-bundler ES5/Safari 15 compatibility and the script budget
  (`TestCoreScriptBudget`).
- Sharded page-exclusive translations out of `internal/gui/assets/i18n.js` into
  `pages/*.i18n.js` verified by `i18n-keys.test.cjs`.
- Consolidated 155 private cross-module core globals onto the internal
  `window.magpieCore` namespace while keeping the public `window.magpie` plugin
  SDK (P1/P5/P6) and Go `ExecJS` bridge hooks strictly untouched, enforced by
  `TestCoreWindowGlobals` (`internal/gui/core_globals_test.go`).
- Audited and removed 23 obsolete legacy Playwright test files (plus dead CSS
  selectors and stale lazy-module allowlist entries) targeting built-in
  agents/providers retired in `d92e26b8` (`claude-desktop`, JetBrains Air,
  Codex App menu-cap, unconnected agent switch-accounts pills, built-in Claude
  tiers/setup-token/risk/import/switch-only, and built-in WorkBuddy risk) while
  preserving all passing shared gateway/UI/plugin regression tests.
