# Gateway Session Aggregation

The Sessions API combines Pi's local session files with a read-only projection
of requests seen by the gateway. Pi is the only built-in local session reader;
plugin Agents and other clients can still appear through the gateway without a
local transcript reader. Agent registration and plugin declarations are
covered by [Agent wiring](agent-wiring.md).

## Identity and projection

The client names a session with `X-Magpie-Session` or a recognized session
header; `X-Magpie-Session` takes precedence for the recorded identity.
`sessionOf` trims the value and limits it to 128 bytes. The gateway returns
that value in `X-Magpie-Session` on the conversation entry points, and listed
browser origins can read the response header through CORS. A request without a
session header gets no session projection or recorded conversation text.
Routing may use its own affinity key, but that does not make a recorded
session. See `sessionOf` in [gateway.go](../../internal/gateway/gateway.go)
and `recordConversation` in [conversations.go](../../internal/gateway/conversations.go).

`usage.AgentOf` resolves the request's client against Pi and enabled plugin
Agent declarations; an unknown client keeps its product name. Recording uses
that resolved Agent and the client's session ID. An explicit client path also
resolves an installed plugin alias before both usage and recording are saved.
Usage and Sessions projections
apply the user's optional client-to-Agent mapping (`usage.ReportedAs`) to
ledger rows. The mapping is for reporting; routing still uses the client's
own identity. A projected gateway session also retains each original Agent
identity from its ledger rows. When several clients are counted as the same
Agent and session, titles, searches, transcripts, exports and recorded sizes
use those identities to read their combined recordings. Changing or removing
the mapping or enabling, editing, or disabling an Agent plugin rebuilds the
projection without rewriting the recordings. The cached Usage summary,
Requests and routing associations use the same identity key, so newly declared
plugin IDs, aliases and User-Agent prefixes also regroup existing records. A
conditional `/api/sessions` poll uses this key too: changing an assignment or
plugin identity returns the updated list even when no request was added.
See
[usage.go](../../internal/usage/usage.go),
[gateway_sessions.go](../../internal/usage/gateway_sessions.go), and
[client_agents.go](../../internal/usage/client_agents.go).

An older gateway could record a request from `/agent/openbot`,
`/agent/obsidian` or `/agent/craft-agents` under the path's name in the ledger
but under a different plugin ID in the recording store when that name was a
plugin alias. Those older rows do not identify the recording's actual Agent, so the
app may be unable to open or delete it with that session, including while the
plugin is still enabled. A changed or removed alias makes the association harder
to identify; the retained recording may need manual recovery before its
seven-day expiry. Clearing all saved gateway conversations also removes these
orphaned recordings.

Pi's generated provider block enables `compat.sendSessionAffinityHeaders`,
while a value the user already set is kept. This lets Pi name its session on
the supported protocols. See [pi_protocol.go](../../internal/agent/pi_protocol.go)
and `TestPiNamesItsSessionToTheGateway`. The gateway also passes session and,
when available, subagent context to provider plugins; the plugin host removes
those internal headers before forwarding to the vendor. See
[plugin_session.go](../../internal/gateway/plugin_session.go) and the
[provider plugin reference](provider-plugins.md).

`usage.GatewaySessions` builds its projection from the usage ledger, not
from routing history or agent files. Rows without a session and reported or
rejected rows are excluded. Snapshots and their identity index are cached;
ledger rewrites, pricing and naming changes invalidate the appropriate cache.
The caller supplies native keys to exclude, so a matching Pi session wins
without counting a separate gateway row. `sessions.GatewayKeys` includes a
Pi session's own identity and the IDs of its grouped subagent files.

Pi files are read from `$PI_CODING_AGENT_DIR`, or `~/.pi/agent`, including
its configured session directory. Pi subagent files beside the lead session
or in the configured subagent session directory are grouped with their lead
when their parent can be identified. Their usage is attributed to their own
models, and the tool-result sum is not counted again when their files are
read. See [pi.go](../../internal/sessions/pi.go),
[gateway.go](../../internal/sessions/gateway.go), `TestPiSubagentCalls`,
`TestPiSubagentDeleteRestoreAndGatewayIdentity`,
`TestPluginGatewaySessionRecordingAndManagement`, and
`TestGatewaySessionsRequiresExplicitIdentityAndKeepsModels`.

`/api/sessions/manage` uses `sessions.Manage` to count native sessions and
list the selected Agent, including empty Pi sessions. When more than 32 MiB of
files need a full read, it answers using a cached parse or a short initial
glance and marks the row `pending` while a background read completes. The
page polls until it is ready; glances are not saved as complete parses. See
[manage.go](../../internal/sessions/manage.go),
[manage_quick.go](../../internal/sessions/manage_quick.go) and
`sessions-pending-fill.test.cjs`.

Gateway projections have no path, resume command or terminal action: they
are not linked to a readable local session file. Their rows carry
`gateway: true`; the Sessions page groups them
under "Seen through the gateway" rather than "No folder", and their size is the
text magpie recorded of them (`sessions.GatewaySizes`), shown only when there
is some. The overview's top summaries (`MergeExternalStats`) carry
`gateway: true` too, and Usage › Sessions names such a row "Gateway session"
where a folder would be, with "(prompt not recorded)" when no text was kept,
so it doesn't read as a native session with an empty prompt (#2285: a Pi
subagent whose session file is in a temp folder). Verification:
`TestTopSessionsMarkWhatOnlyTheGatewaySaw`, `sessions-overview.test.cjs`.
`/api/sessions` makes a row only of the gateway sessions its limit can
show: `usage.EachGatewaySession` walks the projection newest first without
a copy, `listedExternal` stops at the limit, and `sessions.EachMerged`
makes each row when the merge reaches it. Every one of ~10k gateway
sessions past the natives' cap was copied three times and made a row on
each poll while a session grew. Verification:
`TestSessionsListMakesOnlyTheGatewayRowsItShows`,
`TestEachMergedMakesOnlyTheRowsItReaches`. Their
models, token totals, start/last timestamps and effective prices come from the
same usage records used by Usage and stats endpoints.

A model the user counts under another ID is priced by the original model ID
before its rows are combined under the usage alias. This applies to gateway
projections and Pi sessions without changing the source ledger or cached
parses. Routing-group names also use their public spelling where the group is
available. See [usagealias.go](../../internal/provider/usagealias.go),
[alias.go](../../internal/sessions/alias.go),
`TestUsageAliasCountsTwoIdsAsOne` and `TestUsageFoundGroupNames`.

The Usage page can clear its figures (CrazyMouse_TT on X): a model's row's
"…" has "Clear usage…", and "Clear all usage…" sits under the lists. Each
asks first, then `POST /api/usage/clear` adds a mark to `usageCleared` in
settings.json ([`settings.ClearUsage`](../../internal/settings/usage.go)):
a provider and model as the Models list names them (the alias, the
provider's shown id), or neither for everything, and the time in Unix
milliseconds. usage.jsonl is never rewritten. The usage pages leave out
each call at or before a mark that matches it
([`cleared.go`](../../internal/usage/cleared.go)): the Overview
(`summarizeFrom`), and the Requests page, its heatmap and the CSV through
`Filter.keepsRow`; the request index keys its meta on the marks
(`clearedKey`), so a cached page is read again. Gateway keys' spending
limits and the allowances' window holds go by `usage.Visit` and the raw log,
so they still count every cleared call: a clear never
lifts a limit, and the confirmation says so. The marks ride the settings
part of a sync, so a clear holds on the computers it syncs with, over
their shared days and the agents' session-file rows too, and a later clear
of the same model or of everything takes an earlier one's place. Usage ›
Sessions is not cleared. Verification: `TestClearedUsageLeavesThePages`,
`TestClearUsageKeepsOneMarkAModel`, `TestUsageClearRoute`,
`usage-clear.test.cjs`.

Routing can use `sessions.Titles` for local Pi titles and falls back to the
first prompt recorded by the gateway. Context uses the same sources, so a
plugin Agent's recorded gateway session can also have a title. These views
use the same visible sources and deletion cutoffs as the Sessions page. See
[trace.go](../../internal/gui/trace.go), [context.go](../../internal/gui/context.go)
and `TestSessionTitlesFallBackToFirstPrompt` and `TestContextSessionTitles`.

A gateway projection can be deleted (lc on Discord). `sessions.DeleteGateway`
moves its recorded text folders (`gateway-conversations/<date>/<identity hash>`)
into magpie's session trash under `trash/sessions/gateway/`, with a note
marked `gateway`, and adds `{agent, id, last}` to
`gateway-sessions-hidden.json` in the config directory for each original
client. A session combining several mapped clients has one trash entry that
holds all its recorded text; restoring it restores every source and removes
that deletion's hidden markers. Newer markers identify each deleted source,
so mapping another client to the same displayed Agent and session does not
hide that client's recording. Separate earlier or later deletions keep
their own markers, including when a client mapping changes. Existing
single-client trash notes remain valid. Before source-aware markers existed,
only the displayed Agent and session ID were saved. While that mapping is
still present, its marker also prevents the recording from being read. A
newer request can make the session visible again, but recorded turns at or
before the old marker stay excluded from titles, searches, transcripts,
exports and Memory. If the mapping has since been removed, the old marker
cannot identify which original client owned it: an old recording left under
that client may become visible again. The app does not guess by session ID, because unrelated clients may
use the same ID. `/api/sessions` and
`/api/sessions/manage` leave out a hidden session up to that last request; a
newer request lists it again. The usage ledger is not changed, so Usage,
`/api/sessions/one` and the stats endpoints keep what it spent; titles there
only use visible recordings. Date-filtered statistics use the full session's
visible sources for the title while counting only requests in the chosen
range. The statistics and overview caches are invalidated when deletion
markers or client identities change, so an old title is not served after a
delete. A session with
a request in the last minute is refused as active. Restore moves the text back
(items that expired or were cleared meanwhile are skipped; a session recorded
again on the same day is refused rather than overwritten) and unhides it; it
accepts only items that are that session's identity folders in the store.
Delete forever keeps it hidden. The recording's promises hold in the trash:
the hourly cleanup erases trashed gateway text past the seven days, "Delete
saved conversations…" erases it too (the notes stay, so Restore can still
list the session), and `HasGatewayConversations` counts it. The trash note
is written before the moves. If a move or hidden-marker update fails,
completed moves are rolled back; an incomplete rollback keeps the note and
remaining files for recovery. Across filesystems, a move copies first and
then removes its source; if an error leaves a destination behind, recovery
data is kept. The note supports recovery after a process interruption, but
the moves are not an atomic transaction against power loss.
Implementation: [`internal/sessions/gateway_delete.go`](../../internal/sessions/gateway_delete.go),
`Restore` in [`internal/sessions/manage.go`](../../internal/sessions/manage.go), and
[`internal/gui/sessions_manage.go`](../../internal/gui/sessions_manage.go).

A Pi session's Delete moves its discovered session files and the recorded
gateway projections for its lead and grouped subagents into one trash entry.
The projections are hidden through their latest requests, including every
original client when a mapping combines recordings. Restore moves the native
files and remaining recordings back together and removes that entry's hidden
markers; conflicting destination files leave the entry in the trash. Gateway
recordings in this entry remain subject to the seven-day retention and the
clear-recordings action. A file written in the last minute is treated as
active and deletion is refused. Delete records absolute destination paths even for a relative Pi
session directory. Restore checks that every destination is an absolute path
under the current system's rules and is not already occupied. A rejected destination
leaves the entry in the trash. Resume uses `pi --session <file>` when Pi is
available; a gateway-only session has no native resume command. In normal
mode, existing native trash entries remain visible and use the same restore
validation. Restoring their files does not make their formats readable as Pi
sessions or rebuild vendor-specific indexes. An entry with unrecognized
manifest fields, extra files beside its manifest, or files not listed in it is
left in the trash. A compatible version or manual recovery can handle those
files. Older forgotten-session entries use the gateway trash format;
restoring one also clears its hidden marker. See
[manage.go](../../internal/sessions/manage.go),
[sessions.go](../../internal/sessions/sessions.go),
`TestOldNativeTrashCanBeRestoredAndPurged`,
`TestOldNativeTrashKeepsFilesWhenRestoreCannotProceed`,
`TestOldNativeTrashKeepsAdditionalRecoveryData`,
`TestOldNativeTrashKeepsUnrecordedRecoveryData`,
`TestGatewayTrashKeepsUnrecordedFiles`,
`TestPiDeleteRestoresRelativeSessionDir`, `TestPiGatewayTrashThroughSessionAPI`,
`TestPiGatewayTrashHiddenWriteFailureRollsBack`,
`TestPiGatewayTrashClearAndExpiryKeepNativeFiles` and
`TestOldForgottenSessionCanBeRestored`.

All-time statistics include gateway history older than native files. Calendar
activity and output totals use each session's actual request dates, including
intermediate dates; extending the range rebases existing native calendar indices.

Implementation: [`internal/usage/gateway_sessions.go`](../../internal/usage/gateway_sessions.go),
[`internal/sessions/external.go`](../../internal/sessions/external.go), and
[`internal/gui/sessions.go`](../../internal/gui/sessions.go).

## Permission to read local sessions

`sessions.Reads` in [access.go](../../internal/sessions/access.go) gates
Pi's local session files, including local calls and title reads. The lister
and consumers of already listed files check the choice, so turning reading
off also stops further reads from a cached listing. `Found` currently checks
Pi's local folder; plugin Agent requests remain visible through the gateway
without granting access to local session files.

`settings.SessionReads` stores whether the user was asked, the default for
agents and individual choices. On an install with no saved choice,
`SettleReads` keeps reading enabled if an existing sessions or calls cache
shows that sessions were read before; a fresh install reads none until the
user allows it. If the choice cannot be saved, this run reads none. This rule
sets read permission; it does not migrate agent histories. Settings sync and
restore keep the machine's own choice.

`GET /api/sessions/reads` and `POST /api/sessions/reads` expose the choice;
the Sessions page, Settings and `magpie sessions read` use it. A detected
agent left off in the first selection can be offered again, while one
explicitly kept off is remembered. See
[sessions_reads.go](../../internal/gui/sessions_reads.go) and
`sessions-reads.test.cjs`.

In gateway mode on `magpie web`, `sessions.OwnOff` disables local session
reads regardless of that choice. Lists, transcripts, search, stats and local
calls then omit this machine's native session files, and the trash shows only
what the gateway kept. Gateway usage projections and recorded conversations
remain available. Changing the mode resets session and stats caches. See
[gatewaymode.go](../../internal/gui/gatewaymode.go),
`TestGatewayModeListsNoOwnSessions` and `gateway-mode-sessions.test.cjs`.

## Local Gateway Conversation Recording

The Sessions page offers an explicit, default-off recording switch. Confirmation
discloses that prompts, replies and tool results can contain private files and
code. The switch is a card above the session list that says what is kept and
where (this computer only, up to 7 days and 256 MiB). It shows only where it
applies: on an agent whose list has gateway sessions (`gateway` on a
`/api/sessions/manage` row), in gateway mode, or while recording is on or text
is kept. Its "Delete saved conversations…" shows while
`/api/sessions/manage`'s `recorded` says some text is kept
(`sessions.HasGatewayConversations`, true when the folder can't be read), and
asks in magpie's own dialog first. `Settings.GatewayConversations` is machine-local consent:
`settings.SetGatewayConversations` updates it under the settings file lock.
Other Settings saves retain the latest stored consent under that lock, so an
older snapshot cannot re-enable recording after it is stopped. `KeepOwn`
also prevents sync/restore from enabling it.
`POST /api/sessions/recording` changes this switch; `clear: true` disables it and
erases only locally recorded gateway content (the store and deleted sessions'
text in the trash), leaving usage and native files.
The existing browser-mode authentication guard protects these APIs; this is an
administrator view, not per-caller-key access control.

[`recordConversation`](../../internal/gateway/conversations.go) wraps
`serveAgent` outside protocol translation and gateway middleware. It records
one client-facing exchange, not each retry, only under the session the client
named, using `usage.AgentOf` for the recording's Agent identity and the
client-named session ID. The usage projection can apply the separate reporting
mapping described above. The direct Responses relay is captured too.
Internal helper calls, token counting, embeddings, model listings, and compaction
paths that do not pass through these entry points are not recorded.
Recording adds no header and changes none, so routing and prompt-cache
affinity see the request as the client sent it. The existing protocol
readers handle Chat, Anthropic, Responses and Gemini; streaming replies use the
existing decoders, with completed Responses items retaining custom tool calls.
Only content actually sent through the gateway is available. Images are shown
as placeholders, their base64 taken out before the 8 MiB input cap
(`leanImages`), so a turn of pictures keeps its text (matrix0487 on Discord;
`TestFileIDConversationStillShows`); hidden reasoning, client-only operations and unsupported wire
items cannot be reconstructed. This is not a raw request archive or remote
session synchronization, and existing S3 archives are not imported.

[`SaveGatewayTurn`](../../internal/sessions/gateway.go) stores normalized,
scrubbed exchanges in one append-only `turns.jsonl` per
`gateway-conversations/<UTC date>/<identity hash>/` under
the Magpie config directory, using 0700 directories and 0600 files. Each line is
one bounded turn; legacy per-turn JSON files remain readable until they expire.
An incomplete final append is omitted from reads (marked truncated) and removed
before the next append; complete earlier lines remain available. No headers are
stored. Known secrets and secret-named JSON
fields are scrubbed, but arbitrary sensitive text is not guaranteed removable.
Response capture uses an 8 MiB temporary spool; input is bounded to 8 MiB too.
Normalized turns are bounded to 1 MiB on disk, with a 64 KiB text budget for
each direction and each daily session file bounded to 256 MiB. A full daily
session file rejects further recording that day. Hourly background cleanup removes expired buckets and the
oldest files above 256 MiB; this is a soft store limit between cleanup passes.
Saving a turn does not rescan the whole store, and background traversal and
sorting do not hold the save lock.
Capture, parsing or persistence failure does not change the model response;
filesystem failures are logged without conversation bodies.

Content older than seven days is excluded from reads. The serving gateway
cleans up expired UTC-day buckets at startup and hourly, including with recording
off; the daily layout means physical cleanup can lag the read cutoff by one day.
Disable-and-clear and writes share a lock and recheck the consent generation,
preventing an in-flight request from refilling a cleared store even if recording
is enabled again before that request completes.

`GET /api/sessions/transcript` still prefers a matching native session. Otherwise
it reads a known gateway session's last 128 retained exchanges. A full exact
previous-history prefix is omitted from the next request, while repeated new
messages are preserved. System/tool-definition context is separately collapsed
when unchanged. Compacted, edited or incremental contexts may repeat material;
they are never guessed into a single canonical history. The existing transcript
display bounds apply and truncation is marked. Empty/expired/missing content
has an explicit empty state and all gateway transcripts identify their source.
The page invalidates pending transcript reads on reload or clear. A completed
read updates the current open transcript after redraw, and an older response
cannot replace content fetched after clearing the store.

`GET /api/sessions/markdown` and `POST /api/sessions/export` take the same
choice: a native session is written from its file (`sessions.WriteMarkdown`),
and otherwise a known gateway session from what its transcript reads
(`sessions.WriteGatewayMarkdown`, "Recorded by: magpie's gateway", with a note
when turns or a part's end weren't kept). A magpie that others reach as a
remote magpie has no file of their agents' sessions, so this is the only way
it can export them. Verification: `TestGatewaySessionExportsMarkdown`.

A gateway session without a saved PI-Desktop name is titled from its first
recorded user prompt, when there is one; otherwise it keeps its ID. Routing's
session-title endpoint uses the same gateway title as a fallback. See
[gateway_titler_test.go](../../internal/sessions/gateway_titler_test.go) and
`TestSessionTitlesFallBackToFirstPrompt`.

`GET /api/sessions/search?agent=&q=` searches local Pi transcripts and
recorded gateway transcripts. An unread local session is searched only in its
recorded gateway text. The search normalizes case and whitespace, requires at
least two runes, and excludes system context and images. It reads sessions
newest first with up to four workers, stopping at 200 hits or eight seconds;
the response marks a cut search, and request cancellation stops ongoing work.
See [search.go](../../internal/sessions/search.go),
[sessions_manage.go](../../internal/gui/sessions_manage.go) and
`sessions-search.test.cjs`.

### Searching local session history

`sessions.SearchSaid` builds a local SQLite FTS5 index
(`said-v1.db` beside `sessions.json`) of which words occur in which
readable local sessions. The index does not keep the conversation text; it
selects candidates whose files are then read for snippets. It is built and
refreshed in the background and reports indexing progress. The Pi read
permission and gateway mode apply to its results. The gateway's recorded
transcripts are searched by the per-Agent search above, not by this native
file index.

`GET /api/sessions/said` exposes the index to the Sessions page, and
`GET /api/sessions/transcript?…&find=` opens a matching transcript near the
hit. The opt-in `magpie-sessions` MCP server provides `search_sessions`
and `read_session` locally at `/mcp/magpie/sessions`. These tools read the
local Pi index, not gateway recordings. The server refuses requests from
browsers or other computers, even when they have a gateway key, and applies
the same local-read permission. See
[said_index.go](../../internal/sessions/said_index.go),
[transcript.go](../../internal/sessions/transcript.go),
[sessions_mcp.go](../../internal/gateway/sessions_mcp.go) and
`sessions-said.test.cjs`.

Verification: `TestGatewayConversationNeedsTheClientsSession` and
`TestGatewayConversationClientRequestPrefixedSession` cover client-named
identities; other checks include `TestGatewaySessionHistoryAndCalendar`,
`TestGatewaySessionsNativeWinsBeforeLimits`,
`TestGatewayStatsRebaseNativeCalendar`, `TestCORSKeyThroughTheServer`,
`TestSessionsDeleteGatewaySession`, `TestGatewayDeleteTrashExpires`, `TestGatewayPurgeKeepsItHidden`, `TestGatewayDeleteNothingRecorded` and
`TestGatewayRestoreRefusesForeignItems`; browser
`gateway-conversations.test.cjs`, `sessions-talk.test.cjs`,
`sessions-gateway-delete.test.cjs`, and locale checks.

## Usage over the gateway

`GET /v1/magpie/usage` and `GET /v1/magpie/usage/requests`
([`internal/gateway/usage_api.go`](../../internal/gateway/usage_api.go)) serve
the Usage page's summary and request ledger from the same builders as the
window's `/api/usage` and `/api/usage/requests`
([`internal/usageapi`](../../internal/usageapi/usageapi.go)), read-only and
without conversation text. They follow `/v1/magpie/quotas`' guard: this
machine, or another with an enabled gateway key, behind the same Host check.
A key that is held (`heldKey`: a budget, models or accounts) is refused the
summary and gets the ledger filtered to its own `CallerKey`, with its filter
lists cut to its own rows (`usageapi.OwnPage`): the ledger's facets are drawn
from every call in the period, so without the cut they would name other keys.
`TestUsageOverGateway` covers both, and a red when either cut is removed.
Each gateway row keeps the address its request came from
(`Record.ClientIP`, set in `appendUsage` from `peerAddr`: the connection's
own, never a forwarding header). The window's `/api/usage/requests` has it
for the Usage page's request detail; `/v1/magpie/usage/requests` takes it
out for every caller (`withoutClientIPs`), and sync's `OwnDays` leaves it
out, so it never leaves this computer. CSV export, OTel and middleware
points name their columns and don't carry it. `rowText` packs it, or the
ledger's cache reads it back empty
(`TestUsageRowsKeepTheClientsAddress`, `TestClientIPKeptHereNotShared`).
A held key is refused (`refuseHeld`, 403 `provider.KeyHeldCode`) the
quotas, their history, kept cards and refresh, and `/v1/magpie/concurrency`
(#1981); `/v1/magpie/route` tells it only routes whose `callerKey` is its
own. `Route.CallerKey` (and `CallerKeyName`, the key's name then; never
its secret) is set by `trace.beginFor` from the request's caller, so a
route begun without it is told to no held key. Both go out in the GUI's
trace and the routing history, and the Routing list's By key groups by
them (`TestTraceNamesCallerKey`, `routing-by-key.test.cjs`).
`TestHeldKeyToldNoAccounts` covers every one of these from loopback and
the LAN, for a key held each of the three ways and one held to nothing.
A held key whose owner set `access.Key.Quotas` (#2216) is told the four
quota routes through `scopeQuotas` (`quotas_scope.go`) instead: cards of
providers whose every catalog model `modelAllowed` lets it use, and of
those only accounts `AllowsAccount` lets it use, matched by the card's
`User` against `AccountIDs` (a name two accounts share must be allowed
both; a card no account is known by, only where the list names none of
the provider's). Remote cards (`From`) are never told. A refresh of a
card outside the scope is refused, one naming none reads the scope's
cards only, and a scope with no card answers the cards routes as held.
`TestHeldKeyToldItsOwnQuotas` covers each route for a provider-wide key,
a key with some of a provider's models, an account-held key, a provider's
only key, and a key told nothing, each red when its check is removed.

### Bandwidth

Each gateway request's row keeps `UpBytes` (the bytes its tries put on the
wire, `sentUp`) and `DownBytes` (the bytes read from the vendors' replies,
counted per `Read` by `downCount`, so a stream is counted as it arrives and
nothing is buffered). The same two places add to the gateway's running
totals (`Server.Traffic`, atomic, in
[`upbytes.go`](../../internal/gateway/observability/upbytes.go)), so the totals and the rows
count the same bytes once. Rows sum into `Totals` and into each chart
point's `Part` (`add` from rows, `plus` from the request page's cells).
The Requests chart's Traffic metric draws them per hour/day by model,
provider or agent. `GET /api/usage/traffic` answers the totals with the
requests in flight (`{}` when another magpie serves the gateway); the
Requests card reads it a second apart while it is shown and says
"↑ x/s · ↓ y/s" over the last ~3s while requests are in flight. A plugin's
row counts the local hop to the plugin host. An upload is counted when its
try is sent, so a large body shows as a burst. `TestTrafficCountsWhatRowsCount`,
`TestTrafficCountsAStreamAsItFlows`, `TestSeriesPartsKeepBytes`,
`TestUsageTrafficSaysWhatTheGatewayCounted` and `usage-traffic.test.cjs`
cover it.

What the bytes up were made of (theforeveriris on X: 8.6 GB up over 8169
requests). Every request resends the whole conversation, so ~1 MB a request
is a long context, not a leak. The prompt reader (`promptOf`, already run off
the request path by `inspectPrompt`) adds each piece's length as it reads it
into `Prompt.sent`: the system prompt (with skills and memory), the tools'
definitions, images, and everything read (`all`). A tool result shared by the
files it read counts once (`again`). `upParts` scales those to the bytes
that went on the wire into the row's `UpParts`. A row gets none when its
bytes up aren't its body's: a Responses WebSocket delta, a body whose images
went as files, or a body not read. The request page keeps the parts in
255ths of `UpBytes` in the packed row (`upMix`, flag `rowUpParts`, still 152
bytes). `Totals` sum `UpCalls` (requests that sent any bytes), `UpMeasured`
(the bytes of those with parts) and the three parts, per period and per
agent, model or provider. The Requests card's ↑ opens `#ledUp`. It shows the
bytes a request, a bar of the conversation, tools, system prompt, images and
what wasn't measured, and the bytes of each agent and model. A request's
details say "Made of". `TestPromptKnowsWhatItsBytesWere` (fails if a shared
tool result is counted per file), `TestUpPartsScaleToTheWire`,
`TestLedgerKeepsUpParts`, `TestRowUpPartsKept`, `TestTotalsSumUpParts` and
`usage-upload.test.cjs` cover it. `BenchmarkPromptOfLargeBody` times the
reader on a 1.2 MB body.

### Calls read from Pi's own files

With Pi session reading enabled, `sessions.Calls` reads model calls from
Pi's session files, including usage entries and calls made by Pi subagents.
Calls made through magpie's provider entry are left to the gateway ledger,
which knows the provider and account that answered. A subagent call otherwise
keeps both its displayed lead session ID and its original child session ID:
when a custom provider sends it through the gateway, the child ID, tokens and
end time can match the gateway request so the same call is counted once.
Ambiguous requests are kept separate. Forked entries copied
from the parent are counted with the parent. Files that only grow are read on
from their last complete line, and simultaneous full reads share their result.
See [calls.go](../../internal/sessions/calls.go),
[calls_pi.go](../../internal/sessions/calls_pi.go), `TestPiCalls`,
`TestPiCallsBesideReplies`, `TestPiSubagentCalls`,
`TestPiSubagentGatewayUsage`, `TestPiSubagentGatewayKeepsIndependentCalls` and
`TestPiSubagentRequestsCacheUpgrade`.

A provider plugin can also report its accounts' calls made outside the gateway.
Those calls are ingested as reported usage; the plugin is responsible for
excluding calls it sent through magpie. See
[plugin_outside.go](../../internal/usage/plugin_outside.go) and
[provider-plugins.md](provider-plugins.md).

### Calls an app reports itself

`POST /v1/magpie/usage/requests`
([`internal/gateway/usage_ingest.go`](../../internal/gateway/usage_ingest.go),
#1874) takes calls that never went through magpie, from an app that sends
them straight to its vendor, so the Usage page covers them too. The body is
one record or an array of up to 5000 (32 MiB at most), in `usage.jsonl`'s
shape: `t`, `agent`, `provider`, `model` and `rid` are required; `in`,
`out`, `cache_read`, `cache_write`, `cache_write_1h`, `reasoning`, `ms`,
`ttft_ms`, `first_text_ms`, `flow_ms`, `status`, `cost`, `effort`,
`session`, `err`, `req` and `served` are optional.
Any other field, a quoted number, a negative or out-of-range count, a time
more than an hour ahead or before 2000-01-01T00:00:00Z refuses the whole
post with a 400 that names the record (`error.index`) and the field
(`error.param`), and nothing is written. A past `t` is taken as given,
however old, so a client's history can be backfilled.

- **Who may post:** the GET routes' rule, through the same `lanGuard`:
  this machine, or another with an enabled gateway key while shared. On
  top of that a browser page (`fromBrowser`) needs a key wherever it is,
  since `corsGuard` lets a localhost page through keyless (`Origin: null`
  needs a key there too, #2242), and a held key is refused. `TestUsageIngestAccess`.
- **Writing:** `usage.IngestReported`
  ([`internal/usage/reported.go`](../../internal/usage/reported.go))
  appends under the same mutex and to the same file as `usage.Append`,
  each row with `source: "reported"` and no caller key. A `rid` the log
  already has as reported, or one repeated in the post, is skipped. The
  set of reported rids is read from the log itself, so it survives a
  restart: the first post after one scans the log once, keeping only
  lines that carry the reported mark, and each later post reads only what
  was appended since. The reply counts `accepted` and `skipped` and gives
  each record's `index`, `rid` and `status`, so a re-run of a batch is
  safe.
- **Asked and answered:** `req` and `served` (#3534) are `Record.Requested`
  and `Record.Served`, the Requests page's requested and served model:
  what the client asked for (an alias, a group) and what its vendor's
  reply said answered. Each is checked as `model` is (a string, at most
  256 characters, no control characters) and kept only as sent; a record
  without `served` says nothing of what answered, so it is never filled
  from `model`. `TestUsageIngestRequestedAndServed`.
- **Pricing:** a record with `cost` keeps it (`Record.OwnCost`, the
  `rowOwnCost` flag on a packed row). Without one it is priced at magpie's
  own prices, like a gateway row.
- **Speed:** `first_text_ms` and `flow_ms` (#2637) mean what they do in
  `usage.jsonl` (`Record.FirstText`, `Record.Flow`), so a reported row's
  speed is `usage.DecodeOf`'s, as a gateway row's is, on the server
  (`Row.Decode`, the totals' `DecodeN`) and in `page.js`'s `ledDecode`. A
  row that reasoned tells none without `first_text_ms`; `ThinkPace` and,
  with `flow_ms`, `HeldShare` tell a reply let go in a burst, as does
  `HeldWindowMs`: a window under a second after a wait over four times
  longer. `first_text_ms`
  may not be before `ttft_ms` (the first text is content too) or after `ms`;
  `flow_ms` is the middle 80% of the content's time scaled by 10/8, as
  `firstToken.flowMs` measures it, so it is bounded by `ms` × 10/8, not
  `ms`. `TestUsageIngestTellsSpeed` (the reporter's record), `TestUsageIngestTimesChecked`.
- **Showing:** reported rows count in every total. They also have a source
  of their own (`SourceReported`): `RequestPage.Reported`, `?via=reported`,
  and a fourth cell and a "Reported" badge on the Requests tab.
- **Nothing live:** a reported row only shows on the Usage page.
  `Record.IsReported` keeps it out of a gateway key's budget and spend
  limit (`budget.counts`), a subscription window's holds (and the log's
  start that decides whether a window can be reckoned, `firstOwn`), the
  Sessions page's gateway sessions, what a session was routed to (`Vias`),
  and other live routing decisions. Nothing else is done for it: no OTel
  span, no rate limit, no rest, no alert.

`TestUsageIngest*` and `TestIngestReported*` cover these, including
concurrent posts beside the gateway's own writes, and a backfill of a full
5000-record batch landing on the right 7d/30d/all days.

### Calls to magpie's own MCP tools

An agent's call to a tool of one of magpie's own MCP servers is a row of
`usage.jsonl` too (ferock on Discord): the image server's
`generate_image`, `generate_video` and `generation_result`, vision, web
search, plugin tools and the router's. The row has `source: "mcp"`,
`kind: "mcp"`, operation `execute_tool`, the tool's name as `req`, the
server's name as `host` (`magpie-image`, `magpie-vision`,
`magpie-web-search`, `magpie-tools`, or the Library server a router tool is
of), the agent, the provider and model of the last gateway request the
call made, its duration, its endpoint (the server's path, `stdio` for the
Magpie Image server an agent runs) and, when it failed, the JSON-RPC
error or the `isError` result's first text, clipped by `keepMsg`. Its
arguments are never kept, not even masked.

- **Written by:** `serveMCP` for every `tools/call` (`callMCPTool` in
  [`mcp_calls.go`](../../internal/gateway/mcp_calls.go)). The call's
  context carries an `mcpUse`, which `appendUsage` fills with each model
  row's provider and model; the image server's jobs keep it, so a
  `generation_result` names the model of the job it waited on. A drawing
  still running when its call answers leaves that call's row without a
  model. The stdio Magpie Image server calls the gateway's `/v1/images`
  and `/v1/videos` itself, so it reports each call it answered to the
  gateway's image MCP server with the JSON-RPC method `magpie/toolCalled`
  (`gateway.MCPCalledMethod`, params `MCPCalled`: tool, ms, model,
  error); a tool not Magpie Image's is -32602. Behind the [MCP router](mcp-router.md) it sends none: the router's `tools/call` is the row. An older gateway that
  doesn't know the method just leaves the call unlisted.
- **Counted nowhere:** `Record.IsProbe` is true for these rows, so they
  ride the probe lane above: listed (`probeChunk`, kept as they are),
  never in a total, chart, budget (`budget.counts`) or `Load`. The model
  requests a call made are rows of their own and count as any. The
  index's provider hosts skip them (`sawHost`), as their host is a
  server's name.
- **On the page:** the Requests row has an `MCP` badge (`.src.mcp`,
  muted, no stripe) whose tooltip names the agent, tool and server and
  says the arguments are not kept; the Where cell is the provider and the
  server, the Requested cell the tool, and the status Succeeded or
  Failed. The Purpose filter names `kind:mcp` "MCP tool"
  (`purposeKinds`, `purposes.js`).

`TestMCPToolCallIsARequestRow`, `TestMCPHubCallIsARequestRow`,
`TestMCPCalledFromStdioIsARow`, `TestMCPCallRowsListedNotCounted` and
`usage-ledger-mcp.test.cjs` cover the MCP rows.

### Largest cache write

The Requests page keeps the gateway-served row that wrote the most to cache
(`BigWrite` in [big_write.go](../../internal/usage/big_write.go)). Rows
read from session files have no request to open and are left out. The page
opens the request from its button. See `TestRequestPageBigWrite` and
`usage-big-write.test.cjs`.

### Calls from provider plugins

A request a provider plugin sends its vendor by itself (a cache
keep-alive ping, plugins#592) never passes the gateway. The plugin
reports it through `input.magpie.usage` and `usage.pluginCall` writes it
as a row of agent `magpie` with the plugin's kind (`cache_keepalive`,
"Cache keep-alive" in `purposeKinds`). Unlike a probe it is counted:
priced and in every total (see
[provider-plugins.md](provider-plugins.md#a-request-a-plugin-sends-by-itself)).
`TestPluginKeepaliveIsCounted`.

### Requests magpie sends on its own

The provider editor's Test, Detect APIs and per-model detection, and a
model list's refresh, reach the vendor outside any agent's turn (neiko and
gys619 on Discord: a test left no trace). Each such request is one row of
`usage.jsonl` with `source: "probe"`, agent `magpie`, the provider's id
(the host for one not yet saved), its account, model, endpoint, status,
time and the error clipped to 500 bytes, and a `kind` saying what it was
for: `provider_test`, `api_detect` or `model_list`
([`internal/probelog`](../../internal/probelog/probelog.go)).

- **Marking:** `Provider.ownRequests` marks the context in `Test`,
  `TestModels`, `Detect`, `DetectModels`, `DetectDecide`, `refetch`,
  `fetch`, `List`, `fetchOne` and `fetchDue`; a kind set inside another
  replaces it, so the list a Test fetches is a model list. A request is
  written once: by `Provider.Do`, which then marks the context taken, or
  else by `probelog.Transport`, which `netproxy.Install` puts under
  `http.DefaultClient` for the catalog's list fetches. A plugin's
  model list runs in the plugin host and is not written. Only the host and
  path of a URL are kept, never its query or userinfo.
- **Counted nowhere:** the log's index keeps these rows out of its blocks
  (`logSnapshot.probes`), so `Visit`, `Load`, `Summarize`, a gateway key's
  budget, a window's holds, `Vias`, the heatmap, shared days, `LastSeen`
  and the observers (`Append` skips `observeLedger`) never meet them. The
  request page lists them as a chunk of their own (`probeChunk`) and adds
  them to no total, cell, group, chart or filter count; `?via=` other than
  all leaves them out.
- **A model list answered is no row:** magpie fetches lists by itself
  (start-up's `FetchNew`, the panel's and the Providers page's, and
  `KeepListsFresh`, which asks a Remote magpie every 10 minutes, and
  `KeepRemoteListsFollowed`, as soon as its list changes there), so a
  `model_list` row with a 2xx/3xx status and no error is neither written
  (`usage`'s `probelog.Sink`) nor read back from an older log
  (`quietProbe`, in the index's parse): ferock on Discord, a Requests page
  full of 0-token rows no agent sent. A list that failed is still a row,
  under the Failed filter too, as is every Test and Detect APIs. Older
  lines stay in `usage.jsonl`, read by nothing.
  `TestAnsweredModelListIsNoRow` covers it.
- **Whose:** a row recorded under its host, sent before its provider had
  an id, is listed under the provider saved on that host now
  (`Renames.ProbeOf`), and with none on it, a deleted one's, under the id
  the log's calls to that host were made under (`logSnapshot.hosts`,
  `probeProvider`). A host two providers are or were on stays the host,
  lowercased (yyddbds and cybercaius on Discord).
  `TestProbesOfAProviderBeingAddedListItOnce` and
  `TestProbesOfADeletedProviderStayWithIt` cover it.
- **Showing:** the row's badge is the kind's name ("Test", "Detect APIs",
  "Model list", from `purposeKinds`), and its tooltip and the "magpie's
  own" badge's say it counts in no total (`probeWhy` in
  `plugins/usage/page.js`).

`TestProbeRowsListedNotCounted`, `TestTestWritesItsRequestsDown`,
`TestDetectWritesItsRequestsDown`, `internal/probelog`'s tests and
`usage-ledger-probe.test.cjs` cover these.
`TestReportedTouchesNothingLive` and `TestUsageIngestTouchesNoLimit` go red
when any of the live guards is removed. Browser:
`usage-ledger-reported.test.cjs`.

With 200k reported rows (a 47 MB log), 40 posts of 5000 took 0.4 s in all.
The first post after a restart took 0.45 s to read the rids back, and a
later one about 2 ms. The Usage page's first read builds the log index
(2.1 s, as it does for the gateway's own rows); after that, a page of all
took 27 ms and the all-time summary 215 ms.

### The request feed

`GET /v1/magpie/usage/requests?cursor=` (#6060, rdsaltbo on X) reads the
ledger as changes for a program keeping a ledger of its own. The contract is
in [reference.md](../reference.md); the code is
[`internal/usage/feed.go`](../../internal/usage/feed.go) (state and ids) and
[`internal/usageapi/feed.go`](../../internal/usageapi/feed.go) (the shape).

- **Ids.** `feedKey` makes a row's id from fields its record never mends
  (time, route, session, the ids it carries), not from a name the user can
  rename or a figure that is mended; `feedID` hashes it, with a count for two
  identical lines. A native row is keyed by what the agent's file gave
  (`Record.MessageID` comes from the call's `Msg` and is not persisted).
  Adding a field to a key changes every id: don't.
- **Changes.** Every read runs the whole-ledger `LedgerOfAt(All, …)` (memo
  only for the next page of a read that had more), compares each id's
  `feedVersion` (tokens, outcome, names; not the price) with the journal's,
  and gives each new or changed id the next `seq`; an id no longer in the
  ledger becomes a tombstone (a native row matched to a gateway row, a
  clear). A native call a file brings late is just a new id.
- **Journal.** `usage-feed.jsonl` next to `usage.jsonl`: a header (epoch,
  floor, seq) and one appended, synced line per change, written before the
  read answers so a cursor is never ahead of the file. A torn last line is
  dropped; a bad line elsewhere is a new epoch (`cursor_reset`). Tombstones
  older than `FeedKeep` (30 days) are dropped, the floor raised, and a cursor
  under the floor is `cursor_expired`.
- **Cost.** A read costs a ledger read; poll in minutes. Not tried: a very
  long history (700k+ requests) on the first read, and the journal's size.
- **Scope.** A cursor carries a fingerprint of its filter and key. A held key
  sees its own rows and tombstones only. `TestUsageRequestsFeedOverGateway`
  and the `TestFeed…` tests in `internal/usage/feed_test.go` guard these.
