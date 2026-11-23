package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/filememo"
	"github.com/lovephilo/mini-magpie/internal/fonts"
	"github.com/lovephilo/mini-magpie/internal/lastgood"
	"github.com/lovephilo/mini-magpie/internal/redact"
	"github.com/lovephilo/mini-magpie/internal/steady"
)

// Path is the settings file.
func Path() string { return appdir.Join(Dir(), "settings.json") }

// Dir is the folder every magpie file lives in: the data folder beside a
// portable magpie (appdir.Portable), else ~/.config/magpie.
func Dir() string { return appdir.Config() }

// Portable is the data folder of a portable magpie, or "" when installed.
func Portable() string { return appdir.Portable() }

// Serialize reads with saves too: the editor preserves hard links by
// writing them in place rather than replacing their inode.
var fileMu sync.RWMutex

// writing is set while fileMu is held for a write: what a write is made
// from is read from the disk even while a request holds what was read
// (filememo.Hold), or a change another magpie or the user made in the
// held second would be written over. Only set or read under fileMu.
var writing bool

// lockFile takes fileMu for a write, and returns what lets it go.
func lockFile() (unlock func()) {
	fileMu.Lock()
	writing = true
	return func() {
		writing = false
		fileMu.Unlock()
	}
}

// Load reads the settings; anything missing or unreadable is the default.
func Load() Settings {
	fileMu.RLock()
	defer fileMu.RUnlock()
	return load()
}

// LoadChecked is Load, and an error when what the file holds is unknown:
// it is there but can't be read, or it doesn't parse and has no last good
// generation to read instead. The Settings returned then are Load's (the
// defaults), which a caller guarding something with a setting (the
// gateway's allow list) must not take for the user's own: a failed read
// is unknown, never empty. No file, or an empty one, is no settings and
// not an error — the cases Save writes over, where it refuses the others.
func LoadChecked() (Settings, error) {
	fileMu.RLock()
	defer fileMu.RUnlock()
	return loadChecked()
}

// Shared is Load without a copy of its own: the settings every caller of
// Shared is given for the same settings.json, for a look made on each
// gateway request (redaction, wires, efforts, images). Only for reading:
// a caller never writes into its maps or slices (append reallocates, as
// each slice is held at its length), and one that changes anything takes
// Load's copy instead. Unreadable, it is Load's defaults as they are.
func Shared() Settings {
	fileMu.RLock()
	defer fileMu.RUnlock()
	b, err := filememo.Read("settings", Path(), func(b []byte) ([]byte, error) { return b, nil })
	if err != nil {
		return load()
	}
	if s, ok := sharedFor(b); ok {
		return s
	}
	s, err := parse(b)
	if err != nil {
		return s
	}
	if s, ok := sharedFor(b); ok {
		return s
	}
	return s
}

// SharedChecked is Shared with LoadChecked's error: the settings without
// a copy of their own while settings.json parses whole, and LoadChecked's
// copy (or its error) otherwise. Read only, as Shared is: the gateway's
// allow list asks on every request the GUI and gateway serve, and a copy
// each time was most of what a state poll's Settings cost.
func SharedChecked() (Settings, error) {
	fileMu.RLock()
	defer fileMu.RUnlock()
	if !writing {
		if b, err := filememo.Read("settings", pathNow(), func(b []byte) ([]byte, error) { return b, nil }); err == nil {
			if s, ok := sharedFor(b); ok {
				return s, nil
			}
		}
	}
	return loadChecked()
}

// SharedModelIDs is Shared().ModelIDs, read for each model a list is
// built of: only that field is parsed, once per change of the file, and a
// missing file has none without the defaults Shared builds each time.
// Unreadable or unparsable, it is what Shared says. It is shared: the
// caller must not change it.
func SharedModelIDs() map[string]string {
	fileMu.RLock()
	ids, err := filememo.Read("settings-model-ids", pathNow(), func(b []byte) (map[string]string, error) {
		var s struct {
			ModelIDs map[string]string `json:"modelIDs"`
		}
		err := json.Unmarshal(b, &s)
		return s.ModelIDs, err
	})
	fileMu.RUnlock()
	if err == nil {
		return ids
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return Shared().ModelIDs
}

// pathNow is Path, built again only when what it is built from changed:
// SharedModelIDs is read several times for each list, and Path's joins
// were most of what building one allocated.
func pathNow() string {
	k := pathFrom{appdir.Portable(), os.Getenv("XDG_CONFIG_HOME"), os.Getenv("HOME"), os.Getenv("USERPROFILE")}
	if m := lastPath.Load(); m != nil && m.from == k {
		return m.path
	}
	path := Path()
	lastPath.Store(&pathMemo{k, path})
	return path
}

type pathFrom struct{ portable, xdg, home, profile string }

type pathMemo struct {
	from pathFrom
	path string
}

var lastPath atomic.Pointer[pathMemo]

// sharedFor is the shared Settings parse keeps for contents b, when it
// keeps them.
func sharedFor(b []byte) (Settings, bool) {
	parsed.Lock()
	defer parsed.Unlock()
	if parsed.raw == nil || !bytes.Equal(parsed.raw, b) {
		return Settings{}, false
	}
	if !parsed.normed {
		parsed.norm, parsed.normed = parsed.s.clone().normal().clone(), true
	}
	return parsed.norm, true
}

// load is called with fileMu held for reading or writing.
func load() Settings {
	s, _ := loadChecked()
	return s
}

// loadChecked is LoadChecked, called with fileMu held.
func loadChecked() (Settings, error) {
	var s Settings
	// read again only once the file changed: a look at the agents asks for
	// the settings for every model of every agent (hundreds of reads, a
	// fifth of the Agents page's wait)
	through := filememo.Read[[]byte]
	if writing {
		through = filememo.ReadNow[[]byte]
	}
	b, err := through("settings", Path(), func(b []byte) ([]byte, error) { return b, nil })
	if err != nil {
		if os.IsNotExist(err) {
			// a new install: With window is its default
			s.DockSettled = true
			return s.normal(), nil
		}
		return s.settleDock().normal(), fmt.Errorf("could not read settings at %s: %w", Path(), err)
	}
	return parse(b)
}

// Defaults are the settings of a new install, with no settings.json:
// what `magpie settings list` shows as each one's default, and what
// `magpie settings reset` puts back.
func Defaults() Settings {
	return Settings{DockSettled: true}.normal()
}

// settleDock reads a Dock choice written before With window was the
// default (DockSettled unset) as that magpie did: no choice is Hide.
func (s Settings) settleDock() Settings {
	if s.DockSettled {
		return s
	}
	if !s.Dock && !s.DockWindow && !s.DockNever {
		s.DockNever = true
	}
	s.DockSettled = true
	return s
}

// parsed is the last settings.json that parsed whole and what it read as,
// before normal (s), and after it for Shared (norm, once asked): a
// gateway request asks for the settings a dozen times over, and parsing
// the file each time was most of what a request allocated. Keyed on the
// bytes themselves, so only the same contents read as the same settings.
var parsed struct {
	sync.Mutex
	raw    []byte
	s      Settings
	norm   Settings
	normed bool
}

// parse is settings.json's contents b read as Settings, from its last good
// generation when b doesn't parse. Each call has a Settings of its own to
// change: the one kept for the same bytes is cloned, never handed out.
func parse(b []byte) (Settings, error) {
	parsed.Lock()
	if parsed.raw != nil && bytes.Equal(parsed.raw, b) {
		s := parsed.s
		parsed.Unlock()
		return s.clone().normal(), nil
	}
	parsed.Unlock()
	var s Settings
	var err error
	parses.Add(1)
	perr := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &s)
	if perr == nil {
		s = s.settleDock()
		// only what parsed whole is kept: a last good generation read in
		// its place is read again, as is a file that can't be read at all
		parsed.Lock()
		parsed.raw, parsed.s, parsed.norm, parsed.normed = bytes.Clone(b), s, Settings{}, false
		parsed.Unlock()
		return s.clone().normal(), nil
	}
	// one left all zero by a crash (#1505) is its last good generation
	bak, ferr := lastgood.Fallback(Path(), b, validSettings)
	if ferr == nil {
		s = Settings{}
		_ = json.Unmarshal(bytes.TrimPrefix(bak, []byte("\xef\xbb\xbf")), &s)
	} else if len(bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))) != 0 {
		err = fmt.Errorf("could not read settings at %s: %w", Path(), perr)
	}
	return s.settleDock().normal(), err
}

// parses counts settings.json's parses (Parses).
var parses atomic.Int64

// Parses is how many times settings.json has been parsed in this process,
// for a test that a look holding the settings doesn't read them again for
// each thing it looks at.
func Parses() int64 { return parses.Load() }

// validSettings is settings.json's contents read as Settings.
func validSettings(b []byte) bool {
	var s Settings
	return json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &s) == nil
}

// CheckProxy says whether p is a proxy setting magpie takes: "" (follow),
// "direct", or an http://, https:// or socks5:// address (host:port
// meaning http). The global Proxy and a provider's own are both checked
// with it.
func CheckProxy(p string) error {
	p = strings.TrimSpace(p)
	if p == "" || p == "direct" {
		return nil
	}
	if IsProxyRef(p) {
		// a saved proxy: one that is there now
		return CheckProxyIn(p, Load().Proxies)
	}
	raw := p
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	if IsSSHAddress(raw) {
		// a login goes with it, which an address alone can't hold
		return fmt.Errorf("an SSH server is added as a saved proxy: Settings › Network › Add proxy › SSH")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, u.Scheme) {
		return fmt.Errorf("proxy must look like http://127.0.0.1:7890 or socks5://127.0.0.1:1080")
	}
	return nil
}

// DefaultPort is the gateway's port unless Settings or MAGPIE_ADDR say
// another.
const DefaultPort = 3425

// CheckPort says what is wrong with a port for the gateway: one from 1024
// to 65535 (below that a system wants an administrator to listen on it),
// or 0 for the default.
func CheckPort(p int) error {
	if p != 0 && (p < 1024 || p > 65535) {
		return fmt.Errorf("the gateway's port is a number from 1024 to 65535, not %d", p)
	}
	return nil
}

// GatewayAddr is where the gateway listens: MAGPIE_ADDR when it is set,
// else the port Settings has, on loopback (Magic_zero on Discord: 3425 was
// taken, and a port of one's own is easier to tell apart).
func GatewayAddr() string {
	if a := os.Getenv("MAGPIE_ADDR"); a != "" {
		return a
	}
	return SavedAddr()
}

// SavedAddr is GatewayAddr with MAGPIE_ADDR left aside: the address of the
// magpie whose settings these are, which one the variable moves (magpie-dev,
// a sandbox) runs beside.
func SavedAddr() string {
	p := Shared().Port
	if p == 0 || CheckPort(p) != nil {
		p = DefaultPort
	}
	return fmt.Sprintf("127.0.0.1:%d", p)
}

// Save validates and writes the settings, preserving current recording
// consent and which agents' sessions may be read.
func Save(s Settings) error {
	defer lockFile()()
	return save(s, false)
}

// save is called under fileMu. Only the consent setter may replace recording.
func save(s Settings, recording bool) error { return saveOwn(s, recording, false) }

// saveOwn is save; reads says s's SessionReads is the one to write, where
// any other save keeps the file's.
func saveOwn(s Settings, recording, reads bool) error {
	defer filememo.Forget() // read again, where a request holds it
	// what is written is settled: a Settings read from an older file was
	// settled as it was read, and one made without reading has its Dock
	// choice read as that file's would be
	s = s.settleDock().normal()
	if !slices.Contains(Themes, s.Theme) {
		return fmt.Errorf("theme must be one of %v, not %q", Themes, s.Theme)
	}
	if s.Accent != "" && !validAccent.MatchString(s.Accent) {
		return fmt.Errorf("accent must be a colour as #rrggbb, not %q", s.Accent)
	}
	if !slices.Contains(Langs, s.Lang) {
		return fmt.Errorf("language must be one of %v, not %q", Langs, s.Lang)
	}
	if !slices.Contains(Trays, s.Tray) {
		return fmt.Errorf("tray must be one of %v, not %q", Trays, s.Tray)
	}
	if s.SessionTerminal != "" && s.SessionTerminal != "system" && !validTerminalBundleID.MatchString(s.SessionTerminal) {
		return fmt.Errorf("session terminal must be an app bundle id or system, not %q", s.SessionTerminal)
	}
	for _, choice := range []*fonts.Face{s.UIFont, s.CodeFont} {
		if err := fonts.Validate(choice); err != nil {
			return err
		}
	}
	if !slices.Contains(Currencies, s.Currency) {
		return fmt.Errorf("currency must be one of %v, not %q", Currencies, s.Currency)
	}
	if s.TrayCurrency != "" && !slices.Contains(Currencies, s.TrayCurrency) {
		return fmt.Errorf("menu bar currency must be usd or cny, not %q", s.TrayCurrency)
	}
	if !slices.Contains(Warmups, s.CodexWarmup) {
		return fmt.Errorf("codex warm-up must be off, week or all, not %q", s.CodexWarmup)
	}
	for _, at := range s.CodexWarmAts {
		if _, _, ok := Clock(at); !ok {
			return fmt.Errorf("a warm-up's time of day must look like 06:00, not %q", at)
		}
	}
	for user, at := range s.CodexWarmAtOf {
		if _, _, ok := Clock(at); at != "off" && !ok {
			return fmt.Errorf("%s's warm-up time of day must look like 06:00 or be off, not %q", user, at)
		}
	}
	if _, _, ok := Clock(s.CheckinAt); s.CheckinAt != "" && !ok {
		return fmt.Errorf("the check-in's time of day must look like 09:00, not %q", s.CheckinAt)
	}
	if !slices.Contains(TrayEvery, s.TrayUsageEvery) {
		return fmt.Errorf("the menu bar's usage is refreshed every %v minutes, not %d", TrayEvery, s.TrayUsageEvery)
	}
	if !slices.Contains(UpdateEveries, s.UpdateEvery) {
		return fmt.Errorf("magpie checks for updates every %v minutes, not %d", UpdateEveries, s.UpdateEvery)
	}
	if !slices.Contains(UpdateChannels, s.UpdateChannel) {
		return fmt.Errorf("the update channel is %q, %q or empty (every version), not %q", UpdateStable, UpdateDaily, s.UpdateChannel)
	}
	if m := s.UpdateMirror; m != "" {
		if u, err := url.Parse(m); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("an update mirror is an http(s) address put before the github.com URL, like https://mirror.example/, not %q", m)
		}
	}
	if s.ImageTimeout < 0 || s.ImageTimeout > ImageTimeoutMost {
		return fmt.Errorf("image generation is given from 1 to %d minutes, or 0 for %d, not %d", ImageTimeoutMost, ImageTimeoutDefault, s.ImageTimeout)
	}
	if !slices.Contains(ImageResolutions, s.ImageResolution) {
		return fmt.Errorf("an image is drawn at 1K, 2K, 4K or the model's own resolution (empty), not %q", s.ImageResolution)
	}
	if s.ClassifyTimeout < 0 || s.ClassifyTimeout > ClassifyTimeoutMost {
		return fmt.Errorf("a routing group's classifier is given from 1 to %d seconds, or 0 for %d, not %d", ClassifyTimeoutMost, ClassifyTimeoutDefault, s.ClassifyTimeout)
	}
	if s.GroupFirstToken < 0 {
		return fmt.Errorf("a routing group's member is given a number of seconds to its first token, or 0 to wait, not %d", s.GroupFirstToken)
	}
	// provider.PatienceOff and provider.PatienceLongest, which settings
	// can't import
	if s.GroupPatience < -1 || s.GroupPatience > 240 {
		return fmt.Errorf("a routing group whose every member is busy waits from 1 to 240 seconds, 0 for 60 or -1 for not at all, not %d", s.GroupPatience)
	}
	if s.SearchCount < 0 || s.SearchCount > SearchCountMost {
		return fmt.Errorf("a search is answered with from 1 to %d results, or 0 for %d, not %d", SearchCountMost, SearchCountDefault, s.SearchCount)
	}
	if s.BusyLoad < 0 || s.BusyLoad >= BusyLoadMost {
		return fmt.Errorf("busy models go last over a load from 1 to %d%%, or 0 for off, not %d", BusyLoadMost-1, s.BusyLoad)
	}
	if s.DayStart < 0 || s.DayStart > 6 {
		return fmt.Errorf("a day starts at an hour from 0 to 6, not %d", s.DayStart)
	}
	if s.UsageAlert < 0 || s.UsageAlert > 100 {
		return fmt.Errorf("a usage alert is at a percentage from 1 to 100, or 0 for off, not %d", s.UsageAlert)
	}
	if s.ResetReminder < 0 || s.ResetReminder > 168 {
		return fmt.Errorf("a reset reminder is from 1 to 168 hours before, or 0 for off, not %d", s.ResetReminder)
	}
	if s.TurnDoneAlert < 0 || s.TurnDoneAlert > 86400 {
		return fmt.Errorf("a turn is said done after 1 to 86400 seconds, or 0 for off, not %d", s.TurnDoneAlert)
	}
	if err := CheckBark(s.BarkServer, s.BarkKey, s.BarkDaily); err != nil {
		return err
	}
	if math.IsNaN(s.BalanceAlert) || math.IsInf(s.BalanceAlert, 0) || s.BalanceAlert < 0 {
		return fmt.Errorf("a balance alert is at an amount of 0 or more (0 for off), not %v", s.BalanceAlert)
	}
	if s.ReplyModel != "" && !slices.Contains(ReplyModels, s.ReplyModel) {
		return fmt.Errorf("a reply's model names %q (the model asked for), %q or %q, not %q", ReplyAsked, ReplyMember, ReplyVendor, s.ReplyModel)
	}
	if s.QuotaReads != "" && s.QuotaReads != "asked" {
		return fmt.Errorf(`allowances are read "" (whenever magpie needs them) or "asked" (only when asked), not %q`, s.QuotaReads)
	}
	if err := CheckPort(s.Port); err != nil {
		return err
	}
	if !slices.Contains(TextSizes, s.TextSize) {
		return fmt.Errorf("text size must be one of %v percent, not %d", TextSizes, s.TextSize)
	}
	s.OTel.Endpoint = strings.TrimRight(strings.TrimSpace(s.OTel.Endpoint), "/")
	if err := s.OTel.Check(); err != nil {
		return err
	}
	if err := checkProxies(s.Proxies); err != nil {
		return err
	}
	s.ProxyNames = rememberProxyNames(s.ProxyNames, s.Proxies)
	s.Proxy = strings.TrimSpace(s.Proxy)
	if err := CheckProxyIn(s.Proxy, s.Proxies); err != nil {
		return err
	}
	if s.Proxy != "" && s.Proxy != "direct" && !IsProxyRef(s.Proxy) {
		s.ProxyCustom = s.Proxy
	}
	s.PluginProxy = strings.TrimSpace(s.PluginProxy)
	if err := CheckProxyIn(s.PluginProxy, s.Proxies); err != nil {
		return fmt.Errorf("plugin downloads: %w", err)
	}
	if s.PluginProxy != "" && s.PluginProxy != "direct" && !IsProxyRef(s.PluginProxy) {
		s.PluginProxyCustom = s.PluginProxy
	}
	s.UpdateProxy = strings.TrimSpace(s.UpdateProxy)
	if err := CheckProxyIn(s.UpdateProxy, s.Proxies); err != nil {
		return fmt.Errorf("updates: %w", err)
	}
	if s.UpdateProxy != "" && s.UpdateProxy != "direct" && !IsProxyRef(s.UpdateProxy) {
		s.UpdateProxyCustom = s.UpdateProxy
	}
	switch s.UpdateSource {
	case "", UpdateSourceSite, UpdateSourceGitHub:
	default:
		return fmt.Errorf("the update source must be site or github, not %q", s.UpdateSource)
	}
	s.Vision = strings.TrimSpace(s.Vision)
	if s.Vision != "" && s.Vision != "off" && !strings.Contains(s.Vision, "/") {
		return fmt.Errorf("the vision model must be a model's id such as openai/gpt-5-mini, or off, not %q", s.Vision)
	}
	s.CodexTitles = strings.TrimSpace(s.CodexTitles)
	if s.CodexTitles != "" && s.CodexTitles != "off" && !strings.Contains(s.CodexTitles, "/") {
		return fmt.Errorf("the model for Codex's titles must be a model's id such as openai/gpt-5-mini, or off, not %q", s.CodexTitles)
	}
	s.CodexDescriptions = strings.TrimSpace(s.CodexDescriptions)
	if s.CodexDescriptions != "" && s.CodexDescriptions != "off" && !strings.Contains(s.CodexDescriptions, "/") {
		return fmt.Errorf("the model for Codex's descriptions must be a model's id such as openai/gpt-5-mini, or off, not %q", s.CodexDescriptions)
	}
	s.CodexPredictions = strings.TrimSpace(s.CodexPredictions)
	if s.CodexPredictions != "" && s.CodexPredictions != "off" && !strings.Contains(s.CodexPredictions, "/") {
		return fmt.Errorf("the model for Codex's composer predictions must be a model's id such as openai/gpt-5-mini, or off, not %q", s.CodexPredictions)
	}
	s.CodexAutoReview = strings.TrimSpace(s.CodexAutoReview)
	if s.CodexAutoReview != "" && s.CodexAutoReview != CodexAutoReviewSession && !strings.Contains(s.CodexAutoReview, "/") {
		return fmt.Errorf("the model for Codex's auto-review must be a model's id such as openai/gpt-5-mini, not %q", s.CodexAutoReview)
	}
	s.CodexSubagentModel = strings.TrimSpace(s.CodexSubagentModel)
	if s.CodexSubagentModel != "" && s.CodexSubagentModel != CodexSubagentLead && !strings.Contains(s.CodexSubagentModel, "/") {
		return fmt.Errorf("the model for Codex's subagents must be a model's id such as codex/gpt-5.5, not %q", s.CodexSubagentModel)
	}
	s.CodexServiceTier = strings.TrimSpace(s.CodexServiceTier)
	if !slices.Contains(CodexServiceTiers, s.CodexServiceTier) {
		return fmt.Errorf("Codex's service tier must be one of %q, not %q", CodexServiceTiers[1:], s.CodexServiceTier)
	}
	s.CodexClient = strings.TrimSpace(s.CodexClient)
	if !slices.Contains(CodexClients, s.CodexClient) {
		return fmt.Errorf("the Codex client must be one of %q, not %q", CodexClients[1:], s.CodexClient)
	}
	s.CodexOpen = strings.TrimSpace(s.CodexOpen)
	if !slices.Contains(CodexOpens, s.CodexOpen) {
		return fmt.Errorf("Open Codex with must be one of %q, not %q", CodexOpens[1:], s.CodexOpen)
	}
	s.RedactRouteTo = strings.TrimSpace(s.RedactRouteTo)
	if s.RedactRouteTo != "" && !strings.Contains(s.RedactRouteTo, "/") {
		return fmt.Errorf("the model for requests masking would change must be a model's id such as provider/model, not %q", s.RedactRouteTo)
	}
	s.CodexCompactModel = strings.TrimSpace(s.CodexCompactModel)
	if s.CodexCompactModel != "" && !strings.Contains(s.CodexCompactModel, "/") {
		return fmt.Errorf("the model for Codex's compaction must be a model's id such as provider/model, not %q", s.CodexCompactModel)
	}
	s.CodexSuggestions = strings.TrimSpace(s.CodexSuggestions)
	if s.CodexSuggestions != "" && !strings.Contains(s.CodexSuggestions, "/") {
		return fmt.Errorf("the model for Codex's prompt suggestions must be a model's id such as provider/model, not %q", s.CodexSuggestions)
	}
	s.Searcher = strings.TrimSpace(s.Searcher)
	var then []string
	for _, v := range s.SearcherThen {
		if v = strings.TrimSpace(v); v != "" && v != "off" && v != s.Searcher && !slices.Contains(then, v) {
			then = append(then, v)
		}
	}
	s.SearcherThen = then
	for _, e := range []*string{&s.VisionEffort, &s.SearcherEffort} {
		if *e = strings.ToLower(strings.TrimSpace(*e)); *e != "" && !slices.Contains(catalog.EffortRank, *e) {
			return fmt.Errorf("a model's reasoning must be one of %s, or empty for the default, not %q", strings.Join(catalog.EffortRank, ", "), *e)
		}
	}
	if s.SearchFirst = strings.TrimSpace(s.SearchFirst); s.SearchFirst == SearchFirstModel {
		s.SearchFirst = ""
	}
	if s.SearchFirst != "" && s.SearchFirst != SearchFirstAPI {
		return fmt.Errorf("web search must go first to %q or %q, not %q", SearchFirstModel, SearchFirstAPI, s.SearchFirst)
	}
	s.ImageGen = strings.TrimSpace(s.ImageGen)
	if s.ImageGen != "" && s.ImageGen != "off" && !strings.Contains(s.ImageGen, "/") {
		return fmt.Errorf("the image generation model must be a model's id such as openai/gpt-image-2, or off, not %q", s.ImageGen)
	}
	s.VideoGen = strings.TrimSpace(s.VideoGen)
	if s.VideoGen != "" && !strings.Contains(s.VideoGen, "/") {
		return fmt.Errorf("the video generation model must be a model's id such as grok/grok-imagine-video, not %q", s.VideoGen)
	}
	rules, err := redact.CheckRules(s.RedactRules)
	if err != nil {
		return err
	}
	s.RedactRules = rules
	if s.RedactActions, err = redactActions(s.RedactActions); err != nil {
		return err
	}
	if s.RedactAllow, err = redactAllow(s.RedactAllow); err != nil {
		return err
	}
	s.AgentOrder, s.AgentsHidden, s.AgentsShown = ids(s.AgentOrder), ids(s.AgentsHidden), ids(s.AgentsShown)
	s.AgentsHere = ids(s.AgentsHere)
	s.UsageOrder = ids(s.UsageOrder)
	s.PluginPageOrder = ids(s.PluginPageOrder)
	s.PanelUsageHidden = ids(s.PanelUsageHidden)
	s.UsageAgentsHidden = ids(s.UsageAgentsHidden)
	s.UsageCardsHidden = ids(s.UsageCardsHidden)
	s.UsageWindowsHidden = ids(s.UsageWindowsHidden)
	s.ClientAgents = clientAgents(s.ClientAgents)
	s.UsageCleared = usageCleared(s.UsageCleared)
	s.TrayUsages = ids(s.TrayUsages)
	s.TrayWindows = trayWindows(s.TrayWindows)
	for i, u := range s.CodexAutoReset {
		s.CodexAutoReset[i] = strings.ToLower(u)
	}
	s.CodexAutoReset = ids(s.CodexAutoReset)
	only := map[string]string{}
	for u, c := range s.CodexAutoResetOnly {
		if u = strings.ToLower(u); (c == "week" || c == "expiring") && slices.Contains(s.CodexAutoReset, u) {
			only[u] = c
		}
	}
	s.CodexAutoResetOnly = nil
	if len(only) > 0 {
		s.CodexAutoResetOnly = only
	}
	for i, u := range s.CodexNoCredits {
		s.CodexNoCredits[i] = strings.ToLower(u)
	}
	s.CodexNoCredits = ids(s.CodexNoCredits)
	for i, u := range s.CodexCreditsLast {
		s.CodexCreditsLast[i] = strings.ToLower(u)
	}
	s.CodexCreditsLast = ids(s.CodexCreditsLast)
	for i, u := range s.CodexCreditsFirst {
		s.CodexCreditsFirst[i] = strings.ToLower(u)
	}
	s.CodexCreditsFirst = ids(s.CodexCreditsFirst)
	s.TrayUsage = ""
	if len(s.TrayUsages) > 0 {
		s.TrayUsage = s.TrayUsages[0]
	}
	// Load may have returned defaults or only part of an unreadable file.
	// Do not replace it, including its permissions, with those values.
	consent := false
	var storedReads *SessionReads
	if b, err := steady.ReadFile(Path()); err == nil {
		b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
		if len(bytes.TrimSpace(b)) != 0 {
			var stored Settings
			if err := json.Unmarshal(b, &stored); err != nil {
				// a file a crash left all zero (#1505) is saved over once it
				// is kept aside, when Load had its last good generation
				bak, ferr := lastgood.Fallback(Path(), b, validSettings)
				if ferr != nil {
					return fmt.Errorf("could not read settings at %s; repair or move that file aside before saving: %w", Path(), err)
				}
				stored = Settings{}
				_ = json.Unmarshal(bytes.TrimPrefix(bak, []byte("\xef\xbb\xbf")), &stored)
			}
			consent = stored.GatewayConversations
			storedReads = stored.SessionReads
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("could not read settings at %s: %w", Path(), err)
	}
	if !recording {
		s.GatewayConversations = consent
	}
	if !reads {
		s.SessionReads = storedReads
	}
	// the file there now is kept first, before anything below can make
	// one: as the last good generation, or aside when it doesn't read
	if err := lastgood.Keep(Path(), validSettings, 0o600); err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// Restrict existing settings without changing the owner's permissions.
	if fi, err := os.Stat(Path()); err == nil && fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(Path(), fi.Mode().Perm()&0o700); err != nil {
			return err
		}
	}
	// Open without truncating: read-only settings must still reject saves,
	// and a new file must have the private mode WriteAtomic will preserve.
	f, err := os.OpenFile(Path(), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := edit.WriteAtomic(Path(), append(b, '\n')); err != nil {
		return err
	}
	// a request holding the catalog holds the settings too: it sees these
	if catalog.Forget != nil {
		catalog.Forget()
	}
	return nil
}
