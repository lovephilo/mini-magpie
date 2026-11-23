// Package settings keeps the few preferences the desktop app has: which
// palette to paint with, which language to speak, how the agents are
// arranged. Everything else magpie knows is derived from the agents' own
// files.
//
// The file is ~/.config/magpie/settings.json; a missing file means "follow
// the system" for both.
package settings

import (
	"runtime"
	"slices"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/capre"
	"github.com/lovephilo/mini-magpie/internal/fonts"
	"github.com/lovephilo/mini-magpie/internal/redact"
)

// CodexAutoReviewSession is the CodexAutoReview that runs Codex's
// auto-review on the session's own model.
const CodexAutoReviewSession = "session"

// CodexSubagentLead is CodexSubagentModel's value that puts every Codex
// subagent on the model its lead's own turns go on, whatever the lead
// names for it in spawn_agent.
const CodexSubagentLead = "lead"

// CodexTierStandard is the CodexServiceTier that sends Codex's requests
// with no service tier, the standard one, whatever Codex asked; the
// sentinel codex-rs itself uses for that (SERVICE_TIER_DEFAULT_REQUEST_VALUE).
const CodexTierStandard = "default"

// CodexOpens are the values CodexOpen may take, "" for the default.
var CodexOpens = []string{"", "app", "terminal"}

// CodexClients are the values CodexClient may take, "" for Codex CLI, the
// default. Each is a client OpenAI makes, and only those.
var CodexClients = []string{"", "desktop"}

// CodexServiceTiers are the values CodexServiceTier may take, "" (as
// Codex asks) first.
var CodexServiceTiers = []string{"", CodexTierStandard, "priority", "ultrafast"}

// Settings is what the user chose. "" and "system" both mean "follow the OS".
type Settings struct {
	Theme string `json:"theme,omitempty"` // system | light | dark
	// Colorblind switches chart series (--c1…--c7) to an Okabe–Ito palette
	// and gives each quota curve window, and its legend key, a dash of its
	// own (#2073).
	Colorblind bool `json:"colorblind,omitempty"`
	// ReduceMotion stills magpie's animations as the system's Reduce
	// Motion does, for a computer or phone that the moving Routing page
	// keeps busy (#3813).
	ReduceMotion bool `json:"reduceMotion,omitempty"`
	// NoBird keeps magpie's bird off the loading skeletons and the
	// Plugins page's README, for a small server where its watch for them
	// is work enough to matter (Yayoi_no_yume on X). Off means shown.
	NoBird bool `json:"noBird,omitempty"`
	// Accent is the colour picked for magpie's buttons, links and
	// selection, as #rrggbb; "" keeps magpie's own (CHENGJIAHEGOXIS on
	// X). Each theme draws it as dark or light as its text needs.
	Accent string `json:"accent,omitempty"`
	// Wallpaper is when the picture behind the window's pages was saved,
	// in Unix milliseconds, 0 for none. The picture itself is the file
	// WallpaperPath, set and removed on its own route.
	Wallpaper int64  `json:"wallpaper,omitempty"`
	Lang      string `json:"lang,omitempty"` // system | en | zh
	Tray      string `json:"tray,omitempty"` // what clicking the tray icon opens: panel | window
	// PanelShortcut is the key combination that opens the tray's quick
	// panel from any app (ben hanks on Discord), as Wails names it
	// ("Cmd+Shift+M"); "" is none, the default, so nothing clashes until
	// the user records one. This computer's own (KeepOwn): a Mac's Cmd is
	// another keyboard's Win key, and what is free differs per computer.
	PanelShortcut string `json:"panelShortcut,omitempty"`
	// SessionTerminal is the terminal that opens a resumed session or an
	// agent: a Mac app by bundle id, on Windows wt, pwsh or powershell, on
	// Linux the terminal's program. "" and "system" are the system's (a
	// Mac's .command file association). This computer's own (KeepOwn):
	// another computer may not have that terminal.
	SessionTerminal string `json:"sessionTerminal,omitempty"`
	// Currency displays computed costs in usd or in cny at a live exchange
	// rate (see internal/fx). Vendor-reported balances keep their own units.
	Currency string `json:"currency,omitempty"`
	// TotalCurrency decodes older settings and backups for migration.
	TotalCurrency string `json:"totalCurrency,omitempty"`
	// TrayCurrency is what the menu bar's and the tray tooltip's cost of
	// magpie's totals is in: usd or cny, "" following the totals'
	// (TrayCostIn; onkashiko on X, who wanted the bar and the totals set
	// apart). Every sum is still made in dollars and changed once.
	TrayCurrency string `json:"trayCurrency,omitempty"`
	// ChineseUnits shortens a large count in 万 and 亿 when magpie speaks
	// Chinese (8000 万 rather than 80M); otherwise it is in K, M and B, as
	// prices per million tokens and context windows (200K, 1M) are, in
	// Chinese too (#740). It means nothing in English. It replaces
	// westernUnits, which asked for K/M/B: what that chose is now the
	// default, so an old file's is left unread.
	ChineseUnits bool `json:"chineseUnits,omitempty"`
	// DayStart is the hour a day starts at in usage: 0 is midnight, and 1 to
	// 6 count the small hours before it with the day before (ssharpcc on X,
	// who codes past 1am). The Usage page, its daily cards and the gateway
	// keys' daily and calendar caps cut their days there.
	DayStart int `json:"dayStart,omitempty"`
	// Dock keeps magpie in the Mac's Dock as well as the menu bar, for a
	// menu bar too full to show its icon.
	Dock bool `json:"dock,omitempty"`
	// DockWindow is the With window choice: magpie is in the Dock, and so
	// in Command-Tab, only while its window is open. It is what magpie
	// does with neither Dock nor DockNever set (ShouguangCao on X: the
	// window was out of Command-Tab, so going back to it to paste a key
	// copied elsewhere took the menu bar), so it is still written for an
	// older magpie reading the file, which took none for Hide.
	DockWindow bool `json:"dockWindow,omitempty"`
	// DockNever keeps magpie out of the Dock and Command-Tab even while
	// its window is open, the Hide choice. Dock wins over it.
	DockNever bool `json:"dockNever,omitempty"`
	// DockSettled says this file's Dock choice is read with With window as
	// the default. A file written before that (v0.1.2060) has none, and
	// Hide was its default, stored as nothing: a user who chose Hide can't
	// be told from one who never chose, so such a file with no choice is
	// read as Hide (settleDock), never moved into the Dock by the new
	// default. A new install, with no file, is settled from the start.
	// Every save writes it.
	DockSettled bool `json:"dockSettled,omitempty"`
	// Proxy for magpie's own requests to vendors: "" follows the
	// environment and then the system, "direct" uses none, anything else
	// is the proxy (http://, https:// or socks5://; host:port means http).
	Proxy string `json:"proxy,omitempty"`
	// ProxyCustom is the last proxy of the user's own Proxy held, kept
	// while Proxy is "" or "direct" so that choosing Custom again in
	// Settings brings back the address and login typed (Zane on Discord).
	// Save sets it from Proxy, and it is stored as Proxy is. This
	// computer's own (KeepOwn), as Proxy is.
	ProxyCustom string `json:"proxyCustom,omitempty"`
	// PluginProxy is the proxy magpie downloads plugins through: the
	// plugins list, npm's registry, GitHub, the plugins repo's dist
	// branch, Bun's own download, and bun add, update and git clone
	// (JonahFu on X: GitHub needs a proxy where the vendors don't). ""
	// follows Proxy, as every download did before; "direct" uses none;
	// anything else is the proxy, as Proxy takes it. A plugin's requests
	// to its vendor are API requests and follow Proxy (and the
	// provider's or account's own), never this. This computer's own
	// (KeepOwn), as Proxy is.
	PluginProxy string `json:"pluginProxy,omitempty"`
	// PluginProxyCustom is PluginProxy's ProxyCustom.
	PluginProxyCustom string `json:"pluginProxyCustom,omitempty"`
	// UpdateProxy is the proxy magpie's own update goes through: the
	// update feed, the release notes and the release's file (moonlityu on
	// X: models direct, updates through a proxy). "" follows Proxy, as
	// updates always did; "direct" uses none; anything else is the proxy,
	// as Proxy takes it. A proxy given to one `magpie update --proxy` run
	// comes first. This computer's own (KeepOwn), as Proxy is.
	UpdateProxy string `json:"updateProxy,omitempty"`
	// UpdateProxyCustom is UpdateProxy's ProxyCustom.
	UpdateProxyCustom string `json:"updateProxyCustom,omitempty"`
	// UpdateSource is where magpie's update is read and downloaded from
	// (RootSir and Sakugar_ on X: usemagpie.ai's download is slow, or
	// github.com is the one that works). "" is automatic: usemagpie.ai,
	// then GitHub when it can't be reached; UpdateSourceSite never goes to
	// GitHub; UpdateSourceGitHub never to usemagpie.ai (Stable's release
	// list excepted, which only the site has). The release is held to its
	// signature whichever source gave it. This computer's own (KeepOwn).
	UpdateSource string `json:"updateSource,omitempty"`
	// Proxies are the proxies kept by name (NamedProxy); a proxy choice
	// "@"+id anywhere (Proxy, PluginProxy, a provider's, a key's, an
	// account's) uses one. This computer's own (KeepOwn).
	Proxies []NamedProxy `json:"proxies,omitempty"`
	// ProxyNames remembers each saved proxy's name by id, so a choice that
	// outlives its proxy can still say which one it was. This computer's own.
	ProxyNames map[string]string `json:"proxyNames,omitempty"`
	OTel       OTel              `json:"otel,omitempty"`
	// GitHubToken is a GitHub token the library's requests to GitHub's
	// API carry, raising its rate limit from 60 requests an hour to 5,000.
	// It is a secret: the Settings page is told only a masked one, and a
	// backup or sync without keys leaves it out, as it does LANKey.
	GitHubToken string `json:"githubToken,omitempty"`
	// Redact keeps secrets in what agents send (API keys, private keys,
	// tokens, passwords) from the vendors behind magpie: they go as
	// placeholders, and come back as they were. RedactPersonal does the same
	// for emails, phone numbers and ID and bank card numbers, and
	// RedactWords for the user's own words. RedactRules are the user's own
	// rules for secrets magpie's don't know (a gateway's oc_sk_… key), a
	// prefix or a pattern each, masked with the secrets while Redact is on.
	// RedactKinds turns the other kinds of personal data on or off one by
	// one, by redact.Categories' ids (ssn, ip, home…), under
	// RedactPersonal: only the user's choices, a kind not in it is as its
	// category's On says. RedactModel has a local model (internal/pii) find
	// what the rules can't as well, a name or an address in free text,
	// under Redact and RedactPersonal; it is this computer's own, as the
	// model is downloaded on it. RedactShape sends a key as a made-up key
	// of its own form (sk_… as another sk_…) instead of a placeholder
	// (redact.Options.Shape; Charles Cao on X). RedactModelName is the
	// local model picked (pii.PrivacyFilter, pii.AstrLinkGuard); "" for
	// none picked, which pii.Choose reads. It is this computer's, as
	// RedactModel is. RedactModelScore is each model's threshold the user
	// set, by its id: masking drops what the model is less sure of (an
	// AstrLink Guard user on X found 0.85 to 0.95 right for it). A model
	// not in it has its own default (pii.Model.MinScore); this
	// computer's too. RedactModelOff is the user turning the model off
	// (Settings → Privacy's Off, a download cancelled, the model deleted):
	// since 2026-10-28 it is on by default (masking.ModelWanted), and
	// RedactModel says the user turned it on. RedactModelAuto says the
	// default downloaded AstrLink Guard: a user who had a model on disk
	// with RedactModel off before then had turned it off, and this one
	// hasn't.
	Redact           bool               `json:"redact,omitempty"`
	RedactModelScore map[string]float64 `json:"redactModelScore,omitempty"`
	RedactShape      bool               `json:"redactShape,omitempty"`
	RedactModel      bool               `json:"redactModel,omitempty"`
	RedactModelName  string             `json:"redactModelName,omitempty"`
	RedactModelOff   bool               `json:"redactModelOff,omitempty"`
	RedactModelAuto  bool               `json:"redactModelAuto,omitempty"`
	// RedactModelDir is the folder the local models are downloaded into
	// (pii.Root), an absolute path on this computer, so a sync never
	// carries it; "" is magpie's cache, as before (MetalHqa on X: the
	// models filled his C: drive).
	RedactModelDir string          `json:"redactModelDir,omitempty"`
	RedactPersonal bool            `json:"redactPersonal,omitempty"`
	RedactKinds    map[string]bool `json:"redactKinds,omitempty"`
	RedactWords    []string        `json:"redactWords,omitempty"`
	// RedactWordsAnyCase matches RedactWords in any case (ZoeCats on
	// Discord); off, the default, a word is matched as written.
	RedactWordsAnyCase bool `json:"redactWordsAnyCase,omitempty"`
	// RedactWordsWhole matches RedactWords only as whole words (acmilan_
	// on Discord); off, the default, a word is found inside longer ones too.
	RedactWordsWhole bool          `json:"redactWordsWhole,omitempty"`
	RedactRules      []redact.Rule `json:"redactRules,omitempty"`
	// RedactActions is what is done with a value of a kind (redact.Hit's
	// Kind: API_KEY, EMAIL, a rule's own…) other than masking it, where
	// the user chose: redact.Warn sends it as written and records it,
	// redact.Block holds the request back. RedactAllow are values sent
	// as written whatever finds them, each whole, in any case (#1977).
	RedactActions map[string]string `json:"redactActions,omitempty"`
	RedactAllow   []string          `json:"redactAllow,omitempty"`
	// RedactRouteTo is the model an agent's request goes to, as written,
	// when masking would change it (jessyoungyu on X: 「百度这家公司怎么样」
	// reached a cloud model as a placeholder): "" masks it as before. Only
	// a model whose every route the user set to go unmasked counts
	// (provider.SkipsRedaction, the gateway's unredactedRoute), judged on
	// each request; one that isn't now is as unset, masked.
	RedactRouteTo string `json:"redactRouteTo,omitempty"`
	// LAN shares the gateway on the local network; remote callers must use
	// named caller keys. LANKey is retained for older Magpie versions.
	// LAN is this computer's own (KeepOwn; Lullaby on Discord: sharing
	// turned on at home came on at work too). LANKey and LANKeyID name the
	// default key, which rides the synced gateway-key store, so they follow
	// the folder: turned on on another computer, sharing there takes up the
	// same key.
	LAN    bool   `json:"lan,omitempty"`
	LANKey string `json:"lanKey,omitempty"`
	// CORSOrigins are the web pages (scheme://host[:port]) and browser
	// extensions (chrome-extension://<id>, moz-extension://<uuid>,
	// safari-web-extension://<uuid>) whose scripts may call the gateway
	// from a browser (#1051): a preflight from one is
	// answered, and its calls carry the CORS headers that let it read the
	// reply, each with an enabled gateway key. None by default: a page
	// gets no CORS headers, as before.
	CORSOrigins []string `json:"corsOrigins,omitempty"`
	// AllowIPs are the addresses (IPs and CIDR ranges) other computers may
	// reach the gateway from at all (lc on Discord); any other is refused
	// 403 even with a gateway key. None: every address, as before. This
	// computer is always let in. MAGPIE_ALLOW_IPS, where set, is used in
	// its place (gateway.AllowIPs). This computer's own (KeepOwn), as LAN
	// is: the addresses are of the network this computer is on.
	AllowIPs []string `json:"allowIPs,omitempty"`
	// MTLS has other computers show a client certificate magpie issued
	// (`magpie mtls`, Settings → Network and sharing) before anything is
	// answered (hhdaxia on X, #5596): the gateway and magpie web's page
	// are served over TLS with magpie's own CA, and a remote request
	// without a good certificate is refused. This computer's own
	// (KeepOwn), as LAN is.
	MTLS bool `json:"mtls,omitempty"`
	// HTTPS serves the gateway and magpie web's page to other computers
	// over https:// (zhangly1 on X: Claude on another computer on the LAN
	// needed https), with the certificate imported in Settings (kept in
	// <dir>/https) or else one magpie's own CA signs for this computer's
	// names and addresses (gateway.ServedCert). This computer may still
	// call plain http://. This computer's own (KeepOwn), as LAN is.
	HTTPS bool `json:"https,omitempty"`
	// FetchPrivate are the private hosts and ranges (a name, name:port, an
	// IP or a CIDR range) magpie may download a URL from that it didn't
	// choose itself: an image or video a request names or a vendor answers
	// with, or a page web_fetch reads. None by default: such a URL is
	// downloaded from public addresses only, whoever sent the request and
	// from wherever (gateway.publicClient). In settings.json only; it names
	// this computer's own network, so it isn't synced (KeepOwn).
	FetchPrivate []string `json:"fetchPrivate,omitempty"`
	// RouterNote is what this computer's MCP router says of itself to the
	// agents that connect to it (packinggoodsllc_07668 on Discord: two
	// magpies, one in China and one in Los Angeles, serve the same tools,
	// and an agent fetching Google should pick the one in Los Angeles):
	// in its initialize instructions, its serverInfo title, and before each
	// tool's description (gateway.hubWhere). "" is this computer's name, said
	// only to an agent on another computer. This computer's own (KeepOwn).
	RouterNote string `json:"routerNote,omitempty"`
	// RouterAllTools gives every agent the router's tools whole. Off, an
	// agent that doesn't search its MCP tools itself and is given more
	// than a few is given two in their place, one that finds a tool and
	// one that runs it (gateway.hubOnDemand; ArvinCharl on X: the tools
	// filled the context). This computer's own (KeepOwn).
	RouterAllTools bool `json:"routerAllTools,omitempty"`
	// RouterNoCode takes the router's code mode away: on by default, every
	// agent given the router is also given run_code, which runs a script
	// that calls its tools and gives back only what the script returns
	// (gateway.hubCodeOn). This computer's own (KeepOwn).
	RouterNoCode bool `json:"routerNoCode,omitempty"`
	// Name is what this magpie is called, said in its web page's browser
	// tab as "<name> · magpie", to tell several deployed ones apart
	// (starballl on X). "" is MAGPIE_NAME, else none (InstanceName). This
	// computer's own (KeepOwn): each magpie is named on its own.
	Name string `json:"name,omitempty"`
	// Port is the gateway's port on this computer, 0 for DefaultPort.
	// MAGPIE_ADDR, where it is set, comes first (GatewayAddr).
	Port int `json:"port,omitempty"`
	// LANKeyID remembers the default named key created when sharing is enabled.
	LANKeyID string `json:"lanKeyId,omitempty"`
	// RequestArchive keeps each call the gateway serves — its headers and
	// bodies both ways, secrets taken out — in the S3 bucket sync keeps
	// its backup in (gateway/archive.go), for looking into a request later.
	RequestArchive bool `json:"requestArchive,omitempty"`
	// RequestArchiveMaxMB is how much of each body the archive keeps, in
	// MiB: 0 for 32, at most 1024 (#447)
	RequestArchiveMaxMB int `json:"requestArchiveMaxMB,omitempty"`
	// RequestArchiveMB is how large the archive grows in the bucket before
	// its oldest calls are removed, in MiB: 0 for 1024. Sync carries it, as
	// every computer writes to the one bucket.
	RequestArchiveMB int `json:"requestArchiveMB,omitempty"`
	// RequestArchiveLocal keeps the request archive on this computer's disk,
	// in magpie's folder (gateway/archive_local.go), while sync has no S3
	// bucket for it (CyberCaius on Discord). Its own switch, separate from
	// RequestArchive, which sync carries to every computer: this computer's
	// own (KeepOwn), so a request body is written to a disk only where the
	// user turned it on.
	RequestArchiveLocal bool `json:"requestArchiveLocal,omitempty"`
	// RequestArchiveLocalMB is how large the archive on this computer grows
	// before its oldest calls are removed, in MiB: 0 for 1024. In
	// settings.json only; this computer's own (KeepOwn).
	RequestArchiveLocalMB int `json:"requestArchiveLocalMB,omitempty"`
	// GatewayConversations is local, opt-in recording of session traffic.
	// Only SetGatewayConversations changes it; other saves keep local consent.
	GatewayConversations bool `json:"gatewayConversations,omitempty"`
	// SessionReads is which agents' own session files magpie may read
	// (RustCats on X: a first open listed every agent's history unasked).
	// Nil is not settled yet (sessions.SettleReads decides it once). Only
	// SetSessionReads changes it; other saves keep what the file holds,
	// and it is this computer's own (KeepOwn): its agents and their files
	// are this computer's.
	SessionReads *SessionReads `json:"sessionReads,omitempty"`
	// CodexWarmup starts a ChatGPT account's next window as soon as the
	// last one resets, with one tiny request, so it counts from then (a
	// Codex window starts at its first use): "" off, "week" the weekly
	// window, "all" the 5-hour one too.
	CodexWarmup string `json:"codexWarmup,omitempty"`
	// CodexWarmAt starts each ChatGPT account's 5-hour window at a time of
	// day of the user's choosing, local "15:04", with the same tiny
	// request: an account whose 5-hour window isn't running then gets one,
	// so the windows line up with the day (06:00 gives three by 21:00, where
	// the first use at 9 gives two by the end of it); "" off. It works
	// with CodexWarmup or without it. It is the first of CodexWarmAts
	// and is kept for earlier versions that read a single time.
	CodexWarmAt string `json:"codexWarmAt,omitempty"`
	// CodexWarmAts are the times of day a ChatGPT account can be warmed,
	// in ascending order and once per day at each time.
	CodexWarmAts []string `json:"codexWarmAts,omitempty"`
	// CodexWarmAtOf is a ChatGPT account's own time of day for that, by
	// its name in lower case, "off" for none: two accounts started hours
	// apart take over from one another, where at one time they run out
	// together (#957). An account not in it has CodexWarmAt.
	CodexWarmAtOf map[string]string `json:"codexWarmAtOf,omitempty"`
	// CodexAutoReset are the ChatGPT accounts (lower-case) that spend one
	// of their rate-limit resets by themselves once their weekly window is
	// used up and no other account can take the request: at most one a
	// week each (see provider.AutoUseCodexReset); and one about to run out
	// unused CodexResetLead before it does, or at once when the account is
	// held up past then (provider.SpendExpiringCodexResets).
	CodexAutoReset []string `json:"codexAutoReset,omitempty"`
	// CodexAutoResetOnly narrows an account in CodexAutoReset to one of
	// those two times (#2078, alanwalk: Codex's own resets come often, so
	// a week used up is worth waiting out, while a card about to run out
	// isn't): "week" for its week used up only, "expiring" for the one
	// about to run out only. An account not in it uses one at both, as
	// every account did before the two were split.
	CodexAutoResetOnly map[string]string `json:"codexAutoResetOnly,omitempty"`
	// CodexResetLead is how many minutes before a reset about to run out
	// unused an account with CodexAutoReset's "expiring" spends it (the
	// owner, 10-30: 把提前用卡的时间做成可配置的): from CodexResetLeadLeast
	// to CodexResetLeadMost, 0 for CodexResetLeadDefault. Earlier loses
	// what the windows have left then (#718), so the default is late.
	// One for every account: whether an account spends one is its own
	// say, how early is the same trade for each. Read through
	// ResetLead, which takes a value out of range for the default.
	CodexResetLead int `json:"codexResetLead,omitempty"`
	// CodexNoCredits are the ChatGPT accounts (lower-case) that don't
	// spend their credits: once a usage window is used up, routing holds
	// the account as used up and goes on to the user's other accounts,
	// groups and fallbacks, where by default the vendor answers on its
	// credits (see provider.CodexCredits).
	CodexNoCredits []string `json:"codexNoCredits,omitempty"`
	// CodexCreditsLast are the ChatGPT accounts (lower-case) that spend
	// their credits only after everything else: once a usage window is
	// used up, routing tries the account after every account, key and
	// fallback not on its credits, instead of in its place. Not one of
	// CodexNoCredits: an account set not to spend them is held.
	CodexCreditsLast []string `json:"codexCreditsLast,omitempty"`
	// CodexCreditsFirst are the ChatGPT accounts (lower-case) that spend
	// their credits before routing moves to another account: a window used
	// up doesn't send requests or Codex's sign-in elsewhere while the
	// account goes on on its credits (jojonas_xyz on X). Not one of
	// CodexNoCredits nor CodexCreditsLast.
	CodexCreditsFirst []string `json:"codexCreditsFirst,omitempty"`
	// PluginCheckins turns a plugin's own daily check-in (auth.checkin)
	// on or off, by the plugin's provider id; one not set is off.
	PluginCheckins map[string]bool `json:"pluginCheckins,omitempty"`
	// PluginOptions are the user's values of the switches plugins declare
	// for their providers (auth.options, #2038): provider id → the
	// option's key → on. A key not here takes the plugin's default.
	PluginOptions map[string]map[string]bool `json:"pluginOptions,omitempty"`
	// CheckinOff are the accounts left out of their vendor's daily
	// check-in while it is on (#1902), each by its entry in the vendor's
	// check-in file: "<site or provider>|<account id>" ("workbuddy|<uid>",
	// "trae-cn|<uid>", a plugin's "<provider>|<sign-in key>", e.g.
	// "autoclaw|autoclaw#x1y2z3"; before plugins#254 a plugin's was
	// "<provider>|<display name>", which provider.adoptLegacyPluginCheckins
	// carries over).
	CheckinOff []string `json:"checkinOff,omitempty"`
	// CheckinAt is the local time of day ("15:04") every daily check-in,
	// built-in and plugin, waits for before it asks for the vendor's day
	// (times_ang on X: 可以调整自动签到的时间吗); "" asks as the day turns,
	// as before. It holds the day's first ask only: the vendor's own turn
	// (a plugin's until) and the tries after it are kept, so no day is
	// skipped (provider.checkinGate).
	CheckinAt string `json:"checkinAt,omitempty"`
	// ReplyModel is what a reply's model name says when the request went
	// out under another name than the one asked for (a group's member, a
	// model's own id, a provider/model id): "" the model the agent asked
	// for (issennknight on Discord: an agent warned that
	// deepseek-v4.1-flash came back as deepseek-v4.1-flash-1017), "member"
	// magpie's provider/model id of the member that answered
	// (workbuddy/glm-5.3-flash), for agents that count usage by it (#822),
	// "vendor" the vendor's own text, as every reply said before the
	// asked-for name (ZoeCats on Discord). One the vendor named as asked
	// keeps the vendor's name, a dated one too. Each is for every agent,
	// Claude Code, Claude Desktop and Codex included (gateway's
	// replyNamingOf). A request's X-Magpie-Response-Model says it for
	// that request alone. "asked" is read as "".
	ReplyModel string `json:"replyModel,omitempty"`
	// MemberModel is ReplyModel "member" as a magpie before ReplyModel
	// kept it: read as that when ReplyModel isn't set, and written beside
	// it for such a magpie (normal).
	MemberModel bool `json:"memberModel,omitempty"`
	// NoLoopGuard lets a streamed reply run on when its reasoning or text
	// is stuck in a loop of the same few lines (#1359). Off, as by
	// default, the gateway ends such a reply with an error.
	NoLoopGuard bool `json:"noLoopGuard,omitempty"`
	// RefusalRetries is how many more times a request the vendor's safety
	// filter refused, with nothing said, is asked of another account or
	// routing group member (#248), unset for every one left. 0 hands the
	// refusal straight back: to an agent on Anthropic's Messages API as
	// the vendor's own reply, stop_reason "refusal", which Claude Code
	// answers by switching to its fallback model itself (DD on Discord).
	RefusalRetries *int `json:"refusalRetries,omitempty"`
	// RetryAfterCap is the longest Retry-After, in seconds, an agent is
	// told (#5371, tlerbao): a plan's quota running out rests its account
	// until the plan's reset, hours away, and an agent with a fallback
	// chain of its own waited that long before it moved on. The account
	// rests as long either way. Unset, the wait goes out as it is.
	RetryAfterCap *int `json:"retryAfterCap,omitempty"`
	// NoAccountDiscovery leaves every agent's sign-in unread (#1535,
	// MaxHaiCom): no credential file, Keychain item or agent CLI is asked
	// who is signed in, and no subscription is offered; API-key providers
	// work as before (see AccountDiscoveryOff, provider/discovery.go). Off,
	// as by default, subscriptions are found as ever. This computer's own
	// (KeepOwn), set only by its own switch or `magpie accounts discovery`.
	NoAccountDiscovery bool `json:"noAccountDiscovery,omitempty"`
	// SignInLinkOnly keeps an account's sign-in page out of the default
	// browser: the window (and the command line) shows its link to copy
	// into a browser the user picks, a separate or fingerprint browser
	// (max2020 on Discord). An MCP server's OAuth sign-in from the Library
	// is kept to its link too (hkxhkxhkx on X). Off, as by default, the
	// page opens as ever. A
	// plugin whose own CLI opens its page (Grok Build on macOS and
	// Windows) still does: magpie can't stop that.
	SignInLinkOnly bool `json:"signInLinkOnly,omitempty"`
	// AgentTelemetryOff turns off the telemetry of every agent with a
	// switch for it, an agent found later too, over each agent's own
	// Telemetry row (agent/telemetry_all.go; OipsAnthony on X). Set only
	// by its route, which writes the agents' files as it changes.
	AgentTelemetryOff bool `json:"agentTelemetryOff,omitempty"`
	// NoUpdatePill keeps the header's Update pill away when a newer magpie
	// is out; UpdateSkip is the one version it was hidden for, and a newer
	// one brings it back. Either way magpie still downloads the version and
	// puts it in as it quits, and Settings' version row still offers it.
	NoUpdatePill bool   `json:"noUpdatePill,omitempty"`
	UpdateSkip   string `json:"updateSkip,omitempty"`
	// NoAutoUpdate stops magpie asking for a newer version by itself, and
	// so downloading one (#472): only Settings' Check, or magpie update,
	// asks then. UpdateEvery is how often it asks otherwise, in minutes:
	// one of UpdateEveries, 0 for every six hours.
	NoAutoUpdate bool `json:"noAutoUpdate,omitempty"`
	UpdateEvery  int  `json:"updateEvery,omitempty"`
	// NoAutoDownload has a check, by the clock or Settings' Check, only
	// say a newer version is out (with its notes and size) rather than
	// download it (#2296): a metered network or a proxy billed by traffic
	// downloads it only on a click (Download update, the header's Update,
	// magpie update). Off, as by default, a newer version is downloaded
	// as soon as it is found.
	NoAutoDownload bool `json:"noAutoDownload,omitempty"`
	// AutoRestart has the app restart into an update it downloaded by
	// itself, once the gateway it serves has nothing in flight, rather than
	// waiting for a click or for quitting (#2096). Off by default: a
	// restart ends the window and whatever an agent sends next waits for
	// the gateway to be back. Nothing happens with NoAutoUpdate on.
	AutoRestart bool `json:"autoRestart,omitempty"`
	// UpdateMirror is a GitHub download mirror an update's file is fetched
	// through, its prefix put before the release's github.com URL
	// (https://mirror.example/https://github.com/…): "" for none, which is
	// the default — magpie names no mirror of its own. The file is still
	// checked against the SHA-256 the update feed at usemagpie.ai gives,
	// never one from the mirror. magpie update mirror sets it.
	UpdateMirror string `json:"updateMirror,omitempty"`
	// UpdateChannel is which versions an update is offered: "" every
	// version as it comes out, the default; UpdateStable ("stable") one a
	// week, the newest that had been out three days as the week began, or
	// an urgent one (a security hole, a ban risk, lost data) at once, from
	// the update feed's ?channel=stable (ssharpcc on X); UpdateDaily
	// ("daily") one a day, the newest that passed its tests, or an urgent
	// one at once, from ?channel=daily (fishmagic80 on X). Settings' Update
	// channel and magpie update channel set it.
	UpdateChannel string `json:"updateChannel,omitempty"`
	// Vision is the model that describes an image to a model that can't see
	// it: a model's id (provider/model, group/<id>), "off" to turn such an
	// image away, or empty for one magpie picks (see gateway.seer).
	Vision string `json:"vision,omitempty"`
	// VisionEffort is how hard the Image recognition model thinks as it
	// reads an image (MOMO on Discord): a level of catalog.EffortRank,
	// fitted to the model's own levels when it is asked, or empty for
	// magpie's choice, the least the model has (gateway.visionEffort).
	VisionEffort string `json:"visionEffort,omitempty"`
	// ImageGen is the model magpie's generate_image tool draws with (the
	// gateway's /v1/images/generations when a request names no model): a
	// model's id, "off", or empty for one magpie picks (gateway.drawer).
	// "off" turns the video a request that names no model gets off too
	// (gateway.videomaker).
	ImageGen string `json:"imageGen,omitempty"`
	// VideoGen is the model a video request that names none is made with
	// (generate_video, the gateway's /v1/videos): a model's id, or empty
	// for one magpie picks (gateway.videomaker). ImageGen's "off" turns it
	// off too.
	VideoGen string `json:"videoGen,omitempty"`
	// ImageTimeout is how long, in minutes, a vendor is given to draw an
	// image and send it (neighbads on X: a slow image endpoint needs more
	// than 5): from 1 to ImageTimeoutMost, 0 for ImageTimeoutDefault.
	// ImageWait reads it.
	ImageTimeout int `json:"imageTimeout,omitempty"`
	// ImageResolution is the resolution the image MCP asks an image to be
	// drawn at when the agent names no size of its own (skingstyle48487 on
	// X): one of ImageResolutions, "" for the model's own. The gateway
	// asks each vendor for it in its own field (gateway's draw_tier.go).
	ImageResolution string `json:"imageResolution,omitempty"`
	// ClassifyTimeout is how long, in seconds, a routing group's classifier
	// is given to say which intent a turn is (#2934: a Kiro subscription's
	// haiku needed more than 8, the default then): from 1 to ClassifyTimeoutMost, 0 for
	// ClassifyTimeoutDefault. ClassifyWait reads it.
	ClassifyTimeout int `json:"classifyTimeout,omitempty"`
	// GroupSink, GroupFirstToken and GroupPatience are what every routing
	// group does that says nothing of its own (jiezhengj on Discord: set
	// once, not in each group), as provider.Group's Sink, FirstToken and
	// Patience: one rate limited with quota left goes to the back; the
	// seconds a member may take to its first token, 0 to wait; the seconds
	// a request is kept while every member is busy, 0 for
	// provider.PatienceDefault and -1 for off. A group that sets its own
	// keeps it (provider.Group.Sinks, FirstTokenOr, Waits).
	GroupSink       bool `json:"groupSink,omitempty"`
	GroupFirstToken int  `json:"groupFirstToken,omitempty"`
	GroupPatience   int  `json:"groupPatience,omitempty"`
	// BusyLoad puts a model whose plugin reports it busier than this
	// percent behind the others it could go to (plugin.ModelLoad,
	// axelburks on Discord): from 1 to BusyLoadMost-1, past 100 for a
	// vendor that queues, 0 for off. A model with no
	// load reported, or one older than plugin.LoadFresh, keeps its place.
	BusyLoad int `json:"busyLoad,omitempty"`
	// Searcher is the provider that searches the web for a model that
	// can't: "<provider>" with the small model magpie picks of it,
	// "<provider>/<model>", or empty for the one magpie picks
	// (gateway.searcher). "off" allows only configured search APIs.
	// One that is gone, off or can't search gives way to magpie's pick.
	Searcher string `json:"searcher,omitempty"`
	// SearcherThen are the searchers asked in turn, in this order, when
	// the one Searcher names fails or finds nothing, each written as
	// Searcher is (axelburks on Discord: a second provider when the first
	// fails). Read only while Searcher names one; magpie's own pick hands
	// on to the next it would pick by itself.
	SearcherThen []string `json:"searcherThen,omitempty"`
	// SearcherEffort is how hard the searcher's model thinks as it searches
	// (MOMO on Discord): a level of catalog.EffortRank, fitted to the
	// model's own levels when it is asked, or empty to send none, the
	// model's own default (gateway.searchEffort).
	SearcherEffort string `json:"searcherEffort,omitempty"`
	// SearchFirst is what a model that can't search the web is searched
	// for with first, when both a provider and a search API can (#928):
	// SearchFirstAPI for the search APIs, the provider's search after them
	// when they fail; empty for the provider first, as before.
	SearchFirst string `json:"searchFirst,omitempty"`
	// SearchAll is that magpie searches for every model, one whose
	// provider searches the web by itself too (cybercaius on Discord):
	// the client's search is answered by the searcher and the search APIs,
	// as for a model that can't, and the provider is sent no search tool.
	// Only while magpie can search for it (gateway.magpieSearches).
	SearchAll bool `json:"searchAll,omitempty"`
	// SearchCount is how many pages a client's search is answered with
	// when it names no count, as Claude Code's WebSearch and Codex's
	// web_search never do (#5545, mdwsk88): from 1 to SearchCountMost, 0
	// for SearchCountDefault. A web_search call that names a count (the
	// web-search MCP server's) is answered with that.
	SearchCount int `json:"searchCount,omitempty"`
	// TrayUsages are the subscriptions and plans whose windows are shown
	// beside the tray icon, in the order shown, each by its provider and
	// account ("claude|a@b.c"); none when empty.
	TrayUsages []string `json:"trayUsages,omitempty"`
	// TrayUsage is TrayUsages' first, all a magpie before them read: a file
	// with it and no TrayUsages shows that one, and it is kept written for
	// an older magpie to go on showing it.
	TrayUsage string `json:"trayUsage,omitempty"`
	// TrayUsageEvery is how often, in minutes, that text is brought up to
	// date; 0 is every 3 (one of TrayEvery).
	TrayUsageEvery int `json:"trayUsageEvery,omitempty"`
	// TrayNoLogos draws the Mac menu bar's cards without their logos: each
	// is its windows stacked alone, a thin line between one card and the
	// next.
	TrayNoLogos bool `json:"trayNoLogos,omitempty"`
	// TrayNoBird leaves magpie's bird out of the Mac menu bar while the
	// cards are there, the cards alone (KevinXC on Discord); a click on one
	// still opens the panel, and with no cards the bird is shown.
	TrayNoBird bool `json:"trayNoBird,omitempty"`
	// TrayNoNumber keeps magpie's icon in Windows' tray while cards are
	// picked; off by default, the icon is the first card's figure
	// (Benjaminliang_1 on X), as Windows' tray shows no text beside it.
	TrayNoNumber bool `json:"trayNoNumber,omitempty"`
	// TrayPace puts each window's Pace number beside its figure in the
	// menu bar ("42% +12%"), as the Usage page's cards have it (fflake33
	// on Discord); off by default, as it widens every card.
	TrayPace bool `json:"trayPace,omitempty"`
	// TrayNoCost leaves money out of magpie's own totals in the menu bar:
	// the today and last-7-days cards, their tooltips and the tooltip with
	// no cards say the tokens alone (BussanQ on Discord); off by default,
	// the cost shown.
	TrayNoCost bool `json:"trayNoCost,omitempty"`
	// TrayWindows are, by subscription or plan (a provider's id, every
	// account of it alike), the windows its menu bar card shows, each by
	// how long it runs ("5h", "7d", "month": gui.trayWindowKind), so a
	// vendor reordering or renaming them changes nothing (StrikingRaw on
	// X: Claude's 5h alone, not two small numbers). A provider not named
	// shows every window, as before; one whose named windows are all gone
	// shows every window too, never an empty card.
	TrayWindows map[string][]string `json:"trayWindows,omitempty"`
	// Lightweight lets the webview of a window closed — the tray panel or
	// the main window — go once it has stayed closed a while, and makes it
	// again when it is opened (#580): less memory, a moment's wait. This
	// computer's own (KeepOwn). Nil is off: a window made again on each
	// opening was too slow to have by default (the owner, 10-21: "太卡");
	// one who turned it on keeps it on (LightweightOn).
	Lightweight *bool `json:"lightweight,omitempty"`
	// QuitNoAsk lets a Quit the user chooses quit at once while agents go
	// through magpie, without the question that names them (gui's
	// quitask.go). Off by default, it asks; the question's "Don't ask
	// again" sets it, and Settings › General › Ask before quitting turns
	// it back off (zhujiu on Discord).
	QuitNoAsk bool `json:"quitNoAsk,omitempty"`
	// RestoreOnQuit puts every connected agent's config back as it was
	// before magpie when the app quits, and connects them again at the
	// next start (tudjam17795 on X; agent.RestoreOnQuit). Off by default:
	// a connected agent keeps magpie as it quits. A quit then needs no
	// question, as nothing is left pointing at a gateway that's gone.
	RestoreOnQuit bool `json:"restoreOnQuit,omitempty"`
	// KeepAwake keeps this computer from going to sleep by itself while
	// agents work through the gateway and for a while after (xiao_wang24004
	// on X; internal/awake). This computer's own (KeepOwn).
	KeepAwake bool `json:"keepAwake,omitempty"`
	// KeepAwakeDisplay keeps the display on too while KeepAwake holds the
	// computer awake (#975, Hu9956: an agent recording the screen to check
	// its work found it locked). This computer's own (KeepOwn).
	KeepAwakeDisplay bool `json:"keepAwakeDisplay,omitempty"`
	// GatewayMode is whether `magpie web` shows only what a gateway serving
	// other machines needs (Player on Discord): "on", "off", or "" to
	// decide by itself — on for `magpie web --gateway`, or with no agents
	// on this machine. This computer's own (KeepOwn).
	GatewayMode string `json:"gatewayMode,omitempty"`
	// QuotaLeft shows a subscription's windows by how much of each is left,
	// not used: the Usage page, the tray panel and the menu bar alike.
	QuotaLeft bool `json:"quotaLeft,omitempty"`
	// QuotaReads is when magpie reads subscriptions' allowances and keys'
	// balances from their vendors (#1518, RooobinYe): "" whenever it needs
	// them (the Usage page and tray, routing, alerts, the switch to an
	// account with room), "asked" only when the user asks — the Usage page
	// opened or refreshed, a card's refresh, `magpie quota`/`accounts`.
	// Otherwise the readings kept from the last time stand, marked as of
	// then; an account the vendor turned away for its quota is still read.
	// This computer's own (KeepOwn): magpie at login comes up before the
	// proxy app, and its reads went out direct.
	QuotaReads string `json:"quotaReads,omitempty"`
	// UsageAlert is how much of a subscription's or plan's window, in
	// percent, is used when magpie says so with a notification (#368):
	// once for each time the window runs, for every window routing counts
	// (not one set aside, as on-demand spending is); 0 is off.
	UsageAlert int `json:"usageAlert,omitempty"`
	// BalanceAlert is the balance a key or account has fallen to when
	// magpie says so, in that balance's own currency or credits, once until
	// it is topped up past it again; 0 is off.
	BalanceAlert float64 `json:"balanceAlert,omitempty"`
	// ResetReminder is how many hours before a renewal magpie says what
	// would be lost by it (#720): a weekly or monthly window with much of
	// it left before it renews, a reset credit unspent before it runs out;
	// once each. 0 is off.
	ResetReminder int `json:"resetReminder,omitempty"`
	// TurnDoneAlert is how many seconds an agent's turn runs, from the
	// user's prompt to its last reply, before magpie says it is done with a
	// notification (itieniu on X): a long task set going while the user
	// works elsewhere. Only turns the app's own gateway serves; 0 is off.
	TurnDoneAlert int `json:"turnDoneAlert,omitempty"`
	// MaskAlert has magpie say with a notification when masking swaps a
	// value it never masked before (Must2333 on X): its kind and how many,
	// never the value, a burst said once and at most once a minute. Only
	// requests the app's own gateway serves; off until turned on.
	MaskAlert bool `json:"maskAlert,omitempty"`
	// BarkServer and BarkKey are where every alert above is also sent as a
	// push to the iOS Bark app (EV_John_Liu on X): the server ("" is
	// https://api.day.app, or a self-hosted Bark server's address) and the
	// device key the app shows. The key is a secret: the Settings page is
	// told only that one is set, and a backup or sync without keys leaves
	// it out, as it does GitHubToken. BarkDaily is the time of day, "HH:MM",
	// a summary is pushed once a day: what today cost and the allowances
	// near their end; "" is off.
	BarkServer string `json:"barkServer,omitempty"`
	BarkKey    string `json:"barkKey,omitempty"`
	BarkDaily  string `json:"barkDaily,omitempty"`
	// PlainNames has the model lists magpie gives agents name each model
	// by its name alone, without its provider's or "routing group" after it
	// (#335) — but for two in one list that would read the same, which keep
	// it (see provider.Labels).
	PlainNames bool `json:"plainNames,omitempty"`
	// PlainOwnNames, with PlainNames off, has those lists name a model the
	// user gave a name of their own by that name alone, just as they wrote
	// it (#92: "Opus 5.5", not "Opus 5.5 · Claude Code"), the vendor's names
	// keeping their provider's after them (see provider.Labels).
	PlainOwnNames bool `json:"plainOwnNames,omitempty"`
	// AgentSuffix is an agent's own Provider in model names, by the id
	// its lists are kept by (lower-cased): "on", "own" or "off", over
	// PlainNames and PlainOwnNames for that agent alone (KillTry27355 on
	// X). An agent it doesn't name follows those two (provider.LabelsFor).
	AgentSuffix map[string]string `json:"agentSuffix,omitempty"`
	// BareModelIDs has the gateway's /v1/models list each model by its id
	// without the provider as well ("gpt-5.6-sol" beside
	// "codex/gpt-5.6-sol"), for clients moved from another proxy that ask
	// for bare ids (love1sbug on X; provider.BareEntries). Off by default.
	BareModelIDs bool `json:"bareModelIDs,omitempty"`
	// BareModelIDsOnly, with BareModelIDs, has the list give a model its
	// bare id in place of the provider/model ids it stands for, not beside
	// them (qQianye on X: a client of a Docker magpie listed every model
	// twice, and a gateway has no Agents page to pick models on). A
	// provider/model id the bare one doesn't reach stays (provider.BareOnly).
	BareModelIDsOnly bool `json:"bareModelIDsOnly,omitempty"`
	// CodexAgentsV1 has the OpenAI models magpie hands Codex — the ChatGPT
	// account's own, their codex/ ids, the groups one is in, and those a
	// provider that seals as that backend does serves (catalog.Model.Seals:
	// a relay of it, brethhbbm on X) — say
	// multi_agent_version "v1" (#141): their subagents are then handed
	// their tasks as text, which a magpie-served subagent can read, where
	// V2's are sealed by OpenAI's server, and it is V1 that a ChatGPT
	// lead's subagent on a magpie-served model needs (a V2 task to a
	// non-ChatGPT model fails). Codex's own features.multi_agent_v2 would
	// still win: where it is on in the config magpie routes, magpie says so
	// (internal/agent/codex.go, and the Settings row) and leaves it to the
	// user to turn off. A thread keeps the version it started with.
	CodexAgentsV1 bool `json:"codexAgentsV1,omitempty"`
	// CodexTitles is where the requests Codex makes for a thread's title
	// (thread_title, thread_title_reconsideration: a hidden turn of their
	// own, on Codex's own model through its ChatGPT sign-in) go (#705): ""
	// as Codex sends them, "off" answered by magpie with no title and sent
	// nowhere, or a model's id (provider/model, group/<id>) that writes it.
	CodexTitles string `json:"codexTitles,omitempty"`
	// CodexDescriptions is where the request Codex makes for a thread's
	// description (thread_description: its own hidden turn, on Codex's own
	// model through its ChatGPT sign-in) goes: "" as Codex sends it, "off"
	// answered by magpie with no description and sent nowhere, or a
	// model's id (provider/model, group/<id>) that writes it. It is not
	// CodexTitles: a description asks for {"description"} alone.
	CodexDescriptions string `json:"codexDescriptions,omitempty"`
	// CodexPredictions is where the request Codex's app makes to predict
	// the user's next message for its composer (composer_predictions: a
	// hidden turn on a fork of the whole conversation, on the thread's own
	// model through its ChatGPT sign-in) goes (#1970, pluo): "" as Codex
	// sends it, "off" answered by magpie with no prediction and sent
	// nowhere, or a model's id (provider/model, group/<id>) that writes it.
	CodexPredictions string `json:"codexPredictions,omitempty"`
	// CodexAutoReview is the model Codex's auto-review (approvals_reviewer
	// = "auto_review": the guardian that decides an approval in the user's
	// place) runs on (#938): a model's id (provider/model, group/<id>) put
	// in every entry of the list magpie hands Codex as
	// auto_review_model_override, which Codex takes before its own
	// codex-auto-review or the conversation's model at low effort. ""
	// leaves the list as it was. CodexAutoReviewSession has each of
	// magpie's entries name itself, so the review runs on the session's
	// model when that is one of magpie's, not on codex-auto-review through
	// the ChatGPT sign-in (cybercaius on Discord).
	CodexAutoReview string `json:"codexAutoReview,omitempty"`
	// CodexSubagentModel is the model the gateway puts every subagent
	// Codex spawns on (a request x-openai-subagent names collab_spawn),
	// whatever model its lead asked for in spawn_agent: a model a ChatGPT
	// account in magpie serves (provider/model), since a subagent's task
	// is sealed for one (willz on Discord). "" leaves each on the model its
	// lead asked for; CodexSubagentLead puts each on the model its lead's
	// own turns go on, even when the lead names another.
	CodexSubagentModel string `json:"codexSubagentModel,omitempty"`
	// CodexServiceTier is the service tier the gateway puts on every
	// request Codex sends, whatever Codex asked (JackyFill on X): "" as
	// Codex asks it (its /fast, Ultra Fast or neither), CodexTierStandard
	// with no tier at all, "priority" (Codex's Fast) or "ultrafast" (its
	// Ultra Fast). Codex's words, as codex-rs ServiceTier::request_value
	// sends them; its Flex is not offered, the ChatGPT backend takes none.
	CodexServiceTier string `json:"codexServiceTier,omitempty"`
	// CodexClient is the Codex client magpie presents to the ChatGPT
	// backend on a signed-in account's requests (ouhthuo on X): "" is Codex
	// CLI (originator codex_cli_rs), "desktop" the Codex app (originator
	// "Codex Desktop"), each with the User-Agent that client sends.
	CodexClient string `json:"codexClient,omitempty"`
	// CodexOpen is what Codex opens in from its Agents row menu
	// (Yink88564391 on X): "app" the Codex desktop app, "terminal" the CLI
	// in a terminal. "" is the app where one is installed, else the
	// terminal. It belongs to this computer.
	CodexOpen string `json:"codexOpen,omitempty"`
	// CodexCompactModel is the model the gateway puts Codex's own
	// compaction of its context on, when it is made by magpie (a model of
	// magpie's, not a ChatGPT account's sealed one). "" leaves each on the
	// session's model.
	CodexCompactModel string `json:"codexCompactModel,omitempty"`
	// CodexSuggestions is the model the Codex app's prompt suggestions
	// (its background ambient_suggestions turn, which reads the project
	// and connected apps, and their safety check) go on: "" as Codex
	// sends them, else a model's id (provider/model, group/<id>). Codex's
	// own Settings › Configuration › Homepage suggestions turns them off.
	CodexSuggestions string `json:"codexSuggestions,omitempty"`
	// FullContext has Codex told a model's whole context window. Off, a
	// window above WorkingWindow is told as WorkingWindow, so long
	// conversations compact earlier instead of sending ever more context.
	FullContext bool `json:"fullContext,omitempty"`
	// GuideHidden: the user put away the Agents page's Get started card
	// (wangye1644294 on X) before finishing it. Kept here, not in the
	// page's storage, so the panel, the window and a reload agree.
	GuideHidden bool `json:"guideHidden,omitempty"`
	// CompactAt is the window told for a longer one when FullContext is
	// off, in tokens: 0 is WorkingWindow (#876: 272K was the only one).
	// A provider's or a model's own (ModelCompacts) comes before it.
	CompactAt int `json:"compactAt,omitempty"`
	// ContextCap is the longest context window any model is told, in
	// tokens, for every model that has no window of its own set by the user
	// (a model's, or its provider's "*"): the one cap that replaces setting
	// each model's (WJaunita45604 on X). 0 is no cap. It only lowers: a
	// model whose window is shorter, or not known, is told what it was.
	ContextCap int `json:"contextCap,omitempty"`
	// ContextCapAll makes ContextCap hold a window the user set themselves
	// too (a model's, or its provider's "*"): the shorter of the two is
	// told. Off, the user's own window wins even when it is longer.
	ContextCapAll bool `json:"contextCapAll,omitempty"`
	// AgentCompacts is Long conversations of an agent's own, by its kind
	// (CompactAgents), over CompactAt and FullContext for that agent alone
	// (molianyin4227 on Discord: models differ, so one size for every
	// agent fits none). An agent with none follows those two (ForAgent).
	AgentCompacts map[string]AgentCompact `json:"agentCompacts,omitempty"`
	// AgentContexts is the context window an agent is told for a model, when
	// it is not the one every agent is told (ul3140773077392 on X: dsh
	// compacts earlier than Codex does at the same window, so its window
	// wants setting apart). By the agent's list id (Agent.ListsFor), then
	// the model as the catalog has it ("provider/model", or "group/<id>"),
	// "provider/*" for every model of a provider, a bare model id for that
	// model at any provider, and "*" for all of them (which only shortens a
	// window, as a provider's "*" does). An agent with none is told the
	// model's own, or a group's.
	AgentContexts map[string]map[string]int `json:"agentContexts,omitempty"`
	// CodexAsyncCompact has Codex (0.163 on) compact a long conversation
	// in the background, while its turn goes on, once it is past
	// CodexAsyncCompactPercent of the model's window (#2490, lantern2077
	// on Discord): [features.async_compaction] enabled in the config Codex
	// is routed through, and capabilities.remote_compaction = "v2" on
	// magpie's provider table, without which Codex never starts one on a
	// provider other than OpenAI's. A value the user set there is theirs
	// and stays (internal/agent/codex_async.go).
	CodexAsyncCompact bool `json:"codexAsyncCompact,omitempty"`
	// CodexAsyncCompactPercent is that share, 1–100; 0 is Codex's own, 65.
	CodexAsyncCompactPercent int `json:"codexAsyncCompactPercent,omitempty"`
	// ChinaMirror is the Plugins page's 「国内镜像」 switch: the plugin list,
	// npm (the plugins' packages and what npm says of them) and Bun's
	// downloads are asked of mirrors in China first, and of their official
	// addresses after (see source.China).
	ChinaMirror bool `json:"chinaMirror,omitempty"`
	// NPMRegistry is the npm registry set on the Plugins page or with
	// `magpie plugin registry`: plugins are installed from it and npm's
	// answers asked of it, before a registry the user's .npmrc, bunfig or
	// shell names and before the 「国内镜像」 switch (plugin.Registry).
	// "" leaves it to those.
	NPMRegistry string `json:"npmRegistry,omitempty"`
	// TextSize is how large the window's and the tray panel's pages are
	// drawn, in percent (one of TextSizes): the webviews' own zoom, as a
	// browser's, so the text and everything around it grow together.
	TextSize int `json:"textSize,omitempty"`
	// UIFont and CodeFont are this computer's installed faces. Nil keeps
	// the platform's stack (or Omarchy's). Sync never replaces them.
	UIFont   *fonts.Face `json:"uiFont,omitempty"`
	CodeFont *fonts.Face `json:"codeFont,omitempty"`
	// How the agents are listed, by agent id. AgentOrder comes first, as
	// ordered; an agent it doesn't name (one installed since) follows in
	// magpie's own order. A hidden agent is folded away at the bottom of the
	// list; a shown one stays in view even while nothing is set on it, which
	// otherwise folds it away too. The agents' own files never hear of it.
	AgentOrder   []string `json:"agentOrder,omitempty"`
	AgentsHidden []string `json:"agentsHidden,omitempty"`
	AgentsShown  []string `json:"agentsShown,omitempty"`
	// AgentsHere are the agents, by id, whose picks (model, effort…) stay
	// on this computer (chenxiang0010 on Discord), as an MCP server can:
	// sync, a Restore and a backup file neither bring another computer's
	// picks in for one nor take this computer's up. This computer's own.
	AgentsHere []string `json:"agentsHere,omitempty"`
	// UsageOrder is how the Usage page's cards are listed, by provider id,
	// as they were dragged there; one it doesn't name follows in magpie's
	// own order. Only the page's: the order providers are tried in is the
	// Providers page's.
	UsageOrder []string `json:"usageOrder,omitempty"`
	// PluginPageOrder is how the sidebar lists the plugins' pages, by page
	// key, as they were dragged there; a page it doesn't name follows.
	PluginPageOrder []string `json:"pluginPageOrder,omitempty"`
	// PanelUsageHidden are the subscriptions, by provider id, that the tray
	// panel's Allowances tab leaves out (H20 on Discord). It is what the
	// panel shows, nothing more: routing, caps, the Usage page and the menu
	// bar's cells still have them. The panel's order is UsageOrder, and it
	// leaves out what UsageCardsHidden and UsageWindowsHidden do too.
	PanelUsageHidden []string `json:"panelUsageHidden,omitempty"`
	// UsageAgentsHidden are the clients, by the id the ledger records them
	// under ("curl", "Go-http-client", an agent's id), that the Usage page's
	// Agents list leaves out (ikunbots on X). It is that list's only: the
	// ledger keeps their calls, and the totals and the chart count them.
	UsageAgentsHidden []string `json:"usageAgentsHidden,omitempty"`
	// UsageCardsHidden are the allowance cards the Usage page's Overview
	// leaves out (whqtian_07012 on Discord), each as its tray card id (the
	// provider id, then "|" and the account when there is one) and "|plan"
	// or "|balance", so StepFun's balance card goes while its plan card
	// stays. Only what is shown: the tray panel's Allowances tab, the menu
	// bar's cells, tooltip and Windows' tray figure, and the TUI's Usage
	// page leave them out too (onkashiko on X; provider.ShownQuotas), while
	// routing, caps and counting keep them. TrayUsages keeps a hidden
	// card's cell, which shows again with the card.
	UsageCardsHidden []string `json:"usageCardsHidden,omitempty"`
	// UsageWindowsHidden are the quota rows of an allowance card that the
	// Overview leaves out (wangshaowei39 on X: Antigravity's Claude & GPT
	// rows unwanted), each as the provider id, "|" and the row's group: a
	// pool's or a model family's name, else the window's name. Every
	// account of the provider alike. A card is never left with none: when
	// every row is named, all show. Only what is shown, there, in the tray
	// panel, the menu bar and the TUI's Usage page.
	UsageWindowsHidden []string `json:"usageWindowsHidden,omitempty"`
	// ClientAgents counts a client magpie doesn't know as one of the agents
	// it does, on the Usage and Sessions pages (#1958, NorethSea): a bridge
	// that starts Codex's app-server under a name of its own
	// ("hermes-codex-thread-bridge") is counted as Codex. Keyed by the
	// client's name as the ledger records it, lower-cased, to the agent's
	// id. Only what the pages report: the ledger keeps the client's own
	// name, and routing, keys, caps and budgets go on by it. A pair taken
	// out counts the client on its own again, the history with it.
	ClientAgents map[string]string `json:"clientAgents,omitempty"`
	// UsageCleared are the user's clears of the Usage page's figures
	// (CrazyMouse_TT on X: a local model benchmarked again from nothing),
	// each the calls up to its time, of one provider's model or of
	// everything. Only what the usage pages report: usage.jsonl keeps every
	// call, and a key's spending limit, the allowances' window holds and
	// the gateway's own reads of its log still count them. It rides the
	// settings part of a sync, so a clear holds on every computer that
	// syncs with this one, other computers' shared days included.
	UsageCleared []UsageClear `json:"usageCleared,omitempty"`
	// Visible narrows the models an agent is shown, by agent id: the
	// families (the tag a provider or group is given), provider ids and
	// group ids its lists hold. An agent it doesn't name is shown them all.
	Visible map[string][]string `json:"visible,omitempty"`
	// HiddenModels are the catalog entries (their ids, "<provider>/<model>"
	// or a group's) taken out of an agent's lists one by one, by agent id,
	// after Visible: a model not named here, a new one among them, is shown.
	HiddenModels map[string][]string `json:"hiddenModels,omitempty"`
	// DisabledModels are models turned off for every request through magpie
	// (#1867), each an exact id or a glob ("*fable*"), matched ignoring case
	// against "<provider>/<model>" and the bare model id: they are left out
	// of every list, and the gateway refuses them on every route.
	DisabledModels []string `json:"disabledModels,omitempty"`
	// PickedModels, for an agent it names, are the only catalog entries its
	// lists show, after Visible (#1337): the user switched the agent to
	// "only models I pick", so a model that comes later, of a new provider
	// or an old one, is not shown until it is ticked. HiddenModels is not
	// read for such an agent. An agent named with no entries is shown none.
	PickedModels map[string][]string `json:"pickedModels,omitempty"`
	// OwnModelsHidden are the agents, by id, whose pickers leave out the
	// models the agent reaches on its own, not through magpie (DeepSeek
	// Harness's own DeepSeek models, #1642): only magpie's are offered, and
	// one the agent is set to stays.
	OwnModelsHidden []string `json:"ownModelsHidden,omitempty"`
	// AgentEfforts are the reasoning efforts the gateway asks for on an
	// agent's requests, by agent id, for an agent whose own config can't
	// carry one (Cursor Private Inference, #1003): one of the levels in
	// provider.MemberEfforts.
	AgentEfforts map[string]string `json:"agentEfforts,omitempty"`
	// OrderedModels is the order an agent's lists put its models in, by
	// agent id and then entry id, as the user dragged them on the Agents
	// page (Codex's, #855): the ones named first, any other after them.
	OrderedModels map[string][]string `json:"orderedModels,omitempty"`
	// FastPicks are the catalog entries ("<provider>/<model>") an agent's
	// picks of are sent in their vendor's fast mode, by agent id (#954):
	// switched by the model in the agent's picker, as a routing group's
	// member is (Group.Fast), without making a group of it.
	FastPicks map[string][]string `json:"fastPicks,omitempty"`
	// UltraPicks are the fast picks an agent's requests for are sent as
	// Ultrafast instead (#1954), by agent id: each is in FastPicks too. An
	// account that doesn't offer Ultrafast on the model is sent priority.
	UltraPicks map[string][]string `json:"ultraPicks,omitempty"`

	// The three maps below, and every one added beside them, are the
	// per-model ones: a field named Model* whose type is a map[string]X,
	// keyed "<provider id>/<model id>" (or "<provider id>/*", for all of
	// that provider's models — CheckModelKey). That is the whole of the
	// convention, and it is what RenamePerModel and the GUI's saving of
	// the settings go by, each of them walking the fields by it rather
	// than by a list kept up to date by hand: a map added here later is
	// moved when a provider is renamed and kept when another page saves
	// the settings, with no line written for it in either place. A field
	// whose keys are not a model's is not one of these, and is not named
	// Model* — Visible, which is by agent id, among them.
	// ModelNames are the names the user gave models, by "<provider
	// id>/<model id>": agents, the gateway's model list and magpie itself
	// show them for the vendor's (see provider.SetModelName).
	ModelNames map[string]string `json:"modelNames,omitempty"`
	// ModelEfforts are the reasoning levels the user keeps of a model's,
	// by "<provider id>/<model id>": the lists magpie hands out offer only
	// those, while the vendor is still asked at any level it has; for a
	// model with no levels known they are the levels given it, and the
	// gateway fits a request to them (see provider.SetModelEfforts,
	// magpie model spec).
	ModelEfforts map[string][]string `json:"modelEfforts,omitempty"`
	// ModelReasonless are the models the user said take no reasoning ask,
	// by "<provider id>/<model id>": magpie offers them no levels and
	// sends them no reasoning field, on any API, though their list says
	// they think (see provider.SetModelReasonless; yuexian7 on Discord: a
	// model models.dev lists with reasoning answered reasoning_effort
	// with 422).
	ModelReasonless map[string]bool `json:"modelReasonless,omitempty"`
	// ModelImages is whether the user said a model takes images, by
	// "<provider id>/<model id>". Absent leaves it to the vendor's list.
	ModelImages map[string]bool `json:"modelImages,omitempty"`
	// ModelPrices is what a model costs the user, in USD per million
	// tokens, by "<provider id>/<model id>", and "*" for every model of
	// that provider: a provider models.dev does not list, or one that
	// resells at a multiplier, is otherwise priced at whatever its maker's
	// list price is. "*/<model id>" (AnyProvider) is that model from any
	// provider not priced above, and a session's model named with no
	// provider at all: one whose provider is gone, or one models.dev no
	// longer lists.
	ModelPrices map[string]ModelPrice `json:"modelPrices,omitempty"`
	// ModelOutputs is the most a reply of a model may hold, by "<provider
	// id>/<model id>", and "*" for every model of that provider. Absent
	// leaves it to the vendor's own list and to models.dev, as a context
	// the user has not set is. A model's own value wins over its
	// provider's, and the agents' own files are told of either
	// (see provider.SetModelOutput).
	ModelOutputs map[string]int `json:"modelOutputs,omitempty"`
	// ModelCompacts is where Codex and Claude Code compact a conversation
	// on a model, by "<provider id>/<model id>", and "*" for every model
	// of that provider (#876): the window they are told when the model's
	// own is longer, over CompactAt and FullContext. One at or above the
	// model's window is its whole window.
	ModelCompacts map[string]int `json:"modelCompacts,omitempty"`
	// ModelWires is the name to send a vendor for a model magpie knows by
	// another, by "<provider id>/<model id>", and "*" for every model of that
	// provider. A "*" in the name is the model itself, so one name covers a
	// relay that namespaces its models — vendor-c/* asks for model-3 as
	// vendor-c/model-3 — while a name with no "*" in it sends every model of
	// that key under that one name. Everything else — the catalog agents see,
	// the routing groups, the usage records and what a call is priced at —
	// keeps the name magpie knows the model by.
	ModelWires map[string]string `json:"modelWires,omitempty"`
	// ModelIDs are the ids the user lists a provider's models by, from
	// "<provider id>/<the id magpie lists it by>" to the id the provider
	// itself serves it under (zeewell on X: deepseek-v4.1-flash-1017 known
	// as deepseek-v4.1-flash). The model is listed, picked, grouped, found
	// in routing groups, limited by gateway keys and recorded in usage by
	// that id, and a request for it goes out under the provider's own, as
	// a ModelWires name does (Wires). Keyed by the id it is known by, so one
	// id of a provider is one of its models; a model of the provider's own
	// with that id is not listed while another goes by it. Absent leaves
	// each model to the provider's id (provider.SetModelID).
	ModelIDs map[string]string `json:"modelIDs,omitempty"`
	// ModelAPIs is the one API a model is asked on at its provider, by
	// "<provider id>/<model id>": chat, responses or anthropic, for a relay
	// whose one key serves some models on one and others on another
	// (01huadalang on Discord). Absent leaves it to the vendor's list and
	// to each URL the provider has (see provider.SetModelAPI).
	ModelAPIs map[string]string `json:"modelAPIs,omitempty"`
	// ModelSameAs is the model another vendor sells under another name
	// that a model is, by "<provider id>/<model id>": the routing groups
	// magpie finds (provider's autoGroups) merge it with that one rather
	// than by its own id, for an id no rule of magpie's matches up
	// (kyzhouxu, #583), and a call to it that no list prices is costed at
	// that model's maker's price (provider.SamePriceIn, #2344). Absent
	// leaves it to its id.
	ModelSameAs map[string]string `json:"modelSameAs,omitempty"`
	// UsageAliases are the model ids the user counts as one in Usage and
	// Sessions, from an id to the name it is counted under
	// ("deepseek-v4.1-flash": "deepseek-flash", SlouchyQuill507 on
	// Discord): what spent the same model under two names is one row there.
	// Only how usage is grouped and shown changes: no request, model list
	// or price reads it (provider.SetUsageAlias). Keyed by a bare model id,
	// not "<provider>/<model>", so it is not named Model* and is not one
	// of the per-model maps a provider's rename moves. Absent is none.
	UsageAliases map[string]string `json:"usageAliases,omitempty"`
	// ModelHeaders are the request headers the user gave one model of a
	// provider, by "<provider id>/<model id>", sent on that provider's
	// requests for the model after the provider's own Headers: a name the
	// provider has too, in any case, is the model's (axelburks on
	// Discord). Absent is the provider's alone (provider.SetModelHeaders).
	ModelHeaders map[string]map[string]string `json:"modelHeaders,omitempty"`
	// ModelSystemPrompts are the system prompts the user gave one model,
	// by "<provider id>/<model id>": the gateway adds the text after the
	// agent's own system prompt on every request for that model, whatever
	// agent sends it (liucl on X). Absent is the agent's prompt as sent
	// (provider.ModelSystemPrompt).
	ModelSystemPrompts map[string]string `json:"modelSystemPrompts,omitempty"`
	// ModelTiers is the speed the user gave one model, by "<provider
	// id>/<model id>": "priority" (Codex's Fast) or "ultrafast", sent on
	// every request for the model of an agent with no fast pick of its own
	// for it (kdajenks on X). Absent is the usual speed
	// (provider.ModelTier).
	ModelTiers map[string]string `json:"modelTiers,omitempty"`
	// ModelKinds is what the user said a model makes, by "<provider
	// id>/<model id>": "image" or "video", for a provider set up with a
	// base URL whose own model list doesn't say so (shen-joe, #1399).
	// Absent leaves it to the vendor's list and the model's name (see
	// provider.SetModelKind).
	ModelKinds map[string]string `json:"modelKinds,omitempty"`
	// The main window's size as it last settled, width and height, so it
	// opens at it again after a restart: the size it is restored to, kept as
	// it was while it is maximised, and a side fitted to a smaller screen
	// keeps the larger one (gui's settle).
	Window []int `json:"window,omitempty"`
	// WindowMaximised: the main window was maximised (zoomed, on the Mac)
	// when it last settled, so it opens maximised again; Window is still the
	// size it is restored to.
	WindowMaximised bool `json:"windowMaximised,omitempty"`
	// WindowAt is where the main window was last left, its top left corner
	// x and y in the system's coordinates across every screen (points on
	// the Mac, DIPs on Windows, X11's pixels on Linux), so it opens there
	// again after a restart rather than in the middle (jorbenzhu on
	// Discord). Kept only while it isn't maximised, full screen or
	// minimised; not at all under Wayland, where a window can't place
	// itself. gui's openAt moves it onto a screen there now.
	WindowAt []int `json:"windowAt,omitempty"`
	// OnTop keeps the main window above other apps' windows, pinned from
	// its title bar's pin (NovaStudiosss on X: Usage and Routing watched
	// while working elsewhere). This computer's own, as the window's size
	// and place are.
	OnTop bool `json:"onTop,omitempty"`
}

// UpdateStable is UpdateChannel's Stable: a version a week, an urgent one
// at once.
const UpdateStable = "stable"

// UpdateDaily is UpdateChannel's Daily: a version a day, the newest that
// passed its tests and has all its files, an urgent one at once.
const UpdateDaily = "daily"

// The values of Settings.UpdateSource; "" is automatic.
const (
	UpdateSourceSite   = "site"
	UpdateSourceGitHub = "github"
)

// What a reply's model name says (ReplyModel): the model asked for is "".
const (
	ReplyAsked  = "asked" // read as ""
	ReplyMember = "member"
	ReplyVendor = "vendor"
)

// ReplyModels are ReplyModel's values besides its default "".
var ReplyModels = []string{ReplyMember, ReplyVendor}

// Arrange puts items in the order the user gave the agents, those named
// first and the rest after in the order they came, and splits off the
// hidden ones, which keep that order too. id names an item's agent.
func Arrange[T any](s Settings, items []T, id func(T) string) (shown, hidden []T) {
	rank := map[string]int{}
	for i, x := range s.AgentOrder {
		if _, dup := rank[x]; !dup {
			rank[x] = i
		}
	}
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b T) int {
		ra, oka := rank[id(a)]
		rb, okb := rank[id(b)]
		switch {
		case oka && okb:
			return ra - rb
		case oka:
			return -1
		case okb:
			return 1
		}
		return 0
	})
	for _, x := range sorted {
		if slices.Contains(s.AgentsHidden, id(x)) {
			hidden = append(hidden, x)
		} else {
			shown = append(shown, x)
		}
	}
	return shown, hidden
}

// ImageTimeoutDefault is the minutes an image is given to be drawn when
// ImageTimeout is 0, and ImageTimeoutMost the most it can be set to.
const (
	ImageTimeoutDefault = 5
	ImageTimeoutMost    = 60
)

// ImageWait is how long a vendor is given to draw an image and send it:
// ImageTimeout's minutes, ImageTimeoutDefault's when it is 0 (or below),
// and no more than ImageTimeoutMost's when settings.json was written by
// hand past it.
func (s Settings) ImageWait() time.Duration {
	m := s.ImageTimeout
	if m < 1 {
		m = ImageTimeoutDefault
	}
	return time.Duration(min(m, ImageTimeoutMost)) * time.Minute
}

// CodexResetLeadDefault is CodexResetLead's minutes when it is unset, and
// CodexResetLeadLeast and CodexResetLeadMost the range it can be set in;
// CodexResetLeads the choices the app's menu offers, besides its Custom…
// (any minutes in range, as the CLI takes). Three minutes is the least
// (shangyuan0818 on Discord asked for less than 15): the loop wakes at the
// lead's start, a try is bounded at two minutes (the pass's), and a
// failed one is tried again a minute after it began, or at once when that
// is past, so a try hung to its bound still leaves a retry with ~56s before
// the reset runs out; at two a hung try leaves none. app.js's RESET_LEADS
// and resetLeadMinutes, and Custom…'s words, say it too.
const (
	CodexResetLeadDefault = 30
	CodexResetLeadLeast   = 3
	CodexResetLeadMost    = 24 * 60
)

var CodexResetLeads = []int{3, 5, 10, 15, 30, 60, 120, 180, 360, 720, 1440}

// ResetLead is how long before a Codex reset about to run out unused it
// is spent by itself: CodexResetLead's minutes, CodexResetLeadDefault's
// when it is 0 or out of range (written by hand), never none.
func (s Settings) ResetLead() time.Duration {
	m := s.CodexResetLead
	if m < CodexResetLeadLeast || m > CodexResetLeadMost {
		m = CodexResetLeadDefault
	}
	return time.Duration(m) * time.Minute
}

// SearchCountDefault is the pages a search is answered with when
// SearchCount is 0, and SearchCountMost the most it can be set to: Brave
// and Tavily return no more than 20.
const (
	SearchCountDefault = 6
	SearchCountMost    = 20
)

// SearchPages is how many pages a search that names no count is answered
// with: SearchCount, SearchCountDefault when it is 0 (or below), and no
// more than SearchCountMost when settings.json was written by hand past it.
func (s Settings) SearchPages() int {
	if s.SearchCount < 1 {
		return SearchCountDefault
	}
	return min(s.SearchCount, SearchCountMost)
}

// BusyLoadMost is past the highest BusyLoad: plugin.LoadMost, the most a
// plugin's reported load is kept at, so a threshold at it moves nothing.
const BusyLoadMost = 10000

// ClassifyTimeoutDefault is the seconds a classifier is given when
// ClassifyTimeout is 0, and ClassifyTimeoutMost the most it can be set to:
// the turn waits on it before it goes anywhere, with nothing sent to its
// agent meanwhile. 15, not 8: a classifier that reasons before it answers
// (MiniMax thinks even asked for none; Grok 4.6 and GPT-6 Luna go no lower
// than low) took 4 to 10 seconds over a real routing prompt, so 8 cut it
// off on most turns and the group lost its intent routing (ESern29751 on
// X). One that doesn't reason answers in a second or two either way.
const (
	ClassifyTimeoutDefault = 15
	ClassifyTimeoutMost    = 60
)

// ClassifyWait is how long a classifier is given to answer:
// ClassifyTimeout's seconds, ClassifyTimeoutDefault's when it is 0 (or
// below), and no more than ClassifyTimeoutMost's when settings.json was
// written by hand past it.
func (s Settings) ClassifyWait() time.Duration {
	n := s.ClassifyTimeout
	if n < 1 {
		n = ClassifyTimeoutDefault
	}
	return time.Duration(min(n, ClassifyTimeoutMost)) * time.Second
}

// TotalCostIn is the display currency for computed costs, defaulting to USD.
func (s Settings) TotalCostIn() string {
	if s.Currency == "cny" {
		return "cny"
	}
	return "usd"
}

// TrayCostIn is the currency, usd or cny, the menu bar's and the tray
// tooltip's totals are shown in: TrayCurrency, else TotalCostIn.
func (s Settings) TrayCostIn() string {
	if s.TrayCurrency == "usd" || s.TrayCurrency == "cny" {
		return s.TrayCurrency
	}
	return s.TotalCostIn()
}

// Themes and Langs are the accepted values, in the order the UI offers them.
var (
	Themes     = []string{"system", "light", "dark"}
	Langs      = []string{"system", "en", "zh", "zh-TW", "ja", "de"}
	Trays      = []string{"panel", "window"}
	Currencies = []string{"usd", "cny"}
	// Warmups lists the values of CodexWarmup, with off stored as "".
	Warmups = []string{"", "week", "all"}
	// TrayEvery are TrayUsageEvery's values, in minutes.
	TrayEvery = []int{1, 3, 5, 10, 30}
	// UpdateChannels are UpdateChannel's values: every version, Daily,
	// Stable.
	UpdateChannels = []string{"", UpdateDaily, UpdateStable}
	// ImageResolutions are ImageResolution's values; "" is the model's own
	ImageResolutions = []string{"", "1K", "2K", "4K"}
	// UpdateEveries are UpdateEvery's values, in minutes.
	UpdateEveries = []int{30, 60, 360, 1440}
	// TextSizes are TextSize's values, in percent. None is under 100: the
	// webviews' zoom on Windows and Linux (Wails' SetZoom) goes no lower.
	// 115 and 120 are the steps between 110 and 125 (WeltAn_X on X: 110
	// small, 125 crowded at 4K and 200%).
	TextSizes = []int{100, 110, 115, 120, 125, 150}
)

// SearchFirst's values: a provider's search first, saved as "", or the
// search APIs first.
const (
	SearchFirstModel = "model"
	SearchFirstAPI   = "api"
)

// DefaultTextSize is the text size of settings that have never had one
// saved. Windows' and Linux's body text is 14px against magpie's 13px at
// 100%, a size smaller than what is around it there, so they start at
// 110% (#914); the Mac's is 13px, as magpie's. A size once saved, 100%
// too, is kept as it is. A var so tests can be any system.
var DefaultTextSize = func() int {
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		return 110
	}
	return 100
}

// validAccent is an Accent other than magpie's own: a colour as #rrggbb.
var validAccent = capre.MustCompile(`^#[0-9A-Fa-f]{6}$`, 7)

// WallpaperPath is the picture behind the window's pages, as it was
// chosen, in magpie's folder.
func WallpaperPath() string { return appdir.Join(Dir(), "wallpaper") }

var validTerminalBundleID = capre.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`, 255)

// LightweightOn says whether lightweight mode is on: only when the user
// turned it on. It was on for a user who never chose, since a hidden
// webview kept for good holds what its page drew while hidden (~20 MB a
// minute on Windows under steady requests, #2515), but each opening then
// waited for the page to load again.
func (s Settings) LightweightOn() bool { return s.Lightweight != nil && *s.Lightweight }
